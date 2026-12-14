//go:build integration

package integration

import (
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

// finalLocation은 b로 address의 인가 요청을 보내 subject의 로그인과 인가를 Hydra 관리 API로 수락한 뒤 마지막 인가 응답의 Location이다.
func finalLocation(t *testing.T, b *browser, address, subject string) string {
	t.Helper()
	login := locationQuery(t, redirected(t, b, address)).Get("login_challenge")
	require.NotEmpty(t, login)
	consent := locationQuery(t, redirected(t, b, hydraAccept(t, "login", login, `{"subject":"`+subject+`"}`))).Get("consent_challenge")
	require.NotEmpty(t, consent)
	return redirected(t, b, hydraAccept(t, "consent", consent, `{"grant_scope":["mcp:read","offline_access"]}`))
}

func TestEnvoyWithFeaturesHydraClientIDMetadataLoopback(t *testing.T) {
	localhost := clientid.LoopbackScheme + "localhost:3118/callback"
	c := newMetadataClient(t, "loopback.example.com", metadataCallback, localhost)
	startClientIDPolicy(t, c)
	_, subject := newNamedMember(t, "회원")
	hydraForm := func(port, host string) string {
		a := newMetadataAuthorization(t, c.id, clientid.LoopbackScheme+"127.0.0.1:"+port+"/callback")
		return a.url() + "&" + url.Values{oauthflow.HostParam: {host}}.Encode()
	}

	t.Run("아무 포트의 localhost redirect URI도 Hydra를 거쳐 같은 localhost 주소로 인가 응답이 돌아오고 그 표기로 토큰을 받는다", func(t *testing.T) {
		port := strconv.Itoa(20000 + int(time.Now().UnixNano()%40000))
		a := newMetadataAuthorization(t, c.id, clientid.LoopbackScheme+"localhost:"+port+"/callback")
		final := finalLocation(t, newBrowser(t), a.url(), subject)
		require.True(t, strings.HasPrefix(final, a.redirectURI+"?"), "Location %q", final)
		a.exchangeAndRefresh(t, codeOf(t, final, a.redirectURI))
	})
	t.Run("클라이언트가 127.0.0.1 표기와 문서에 있는 표기 매개변수로 보낸 처음 요청은 문서의 localhost 표기로 인가 응답이 돌아온다", func(t *testing.T) {
		final := finalLocation(t, newBrowser(t), hydraForm("5000", "localhost"), subject)
		require.True(t, strings.HasPrefix(final, clientid.LoopbackScheme+"localhost:5000/callback?"), "Location %q", final)
	})
	for name, host := range map[string]string{"문서에 없는 표기": "[::1]", "루프백이 아닌 호스트": "example.com"} {
		t.Run("클라이언트가 "+name+"를 표기 매개변수로 보낸 처음 요청은 400 invalid_client로 답하고 어디로도 보내지 않는다", func(t *testing.T) {
			resp := newBrowser(t).do(t, "GET", hydraForm("5000", host), nil, "")
			require.Equal(t, 400, resp.status, "응답 %+v", resp)
			require.Equal(t, clientIDRefused(400), resp.body)
			require.Empty(t, resp.header.Get("Location"))
		})
	}
}
