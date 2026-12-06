//go:build integration

package integration

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithFeaturesHydraClientIDMetadataVerifier(t *testing.T) {
	c := newMetadataClient(t, "verifier.example.com", metadataCallback)
	startHooks(t)
	startClientIDPolicy(t, c)
	consentServer.use(metadataScreen)
	t.Cleanup(func() { consentServer.use("") })
	email, _ := newNamedMember(t, "2단계 회원")
	b := newBrowser(t)
	require.Equal(t, 200, browserLogin(t, b, "", email, nil).status)
	secret := enrolTOTP(t, b)
	a := newMetadataAuthorization(t, c.id, metadataCallback)
	screen := a.metadataLogin(t, b, email, nil, secret)
	require.True(t, strings.HasPrefix(screen, metadataScreen+"?consent_challenge="), "Location %q", screen)
	a.tokenScopes(t, a.decide(t, b, screen, false))

	for _, verifier := range []string{"login_verifier", "consent_verifier"} {
		for name, value := range map[string]string{"빈": "", "공백뿐인": " "} {
			t.Run("같은 브라우저에서 "+name+" "+verifier+"를 붙인 새 인가 요청은 로그인 요청을 만들지 않고 400 invalid_client로 답한다", func(t *testing.T) {
				next := newMetadataAuthorization(t, c.id, metadataCallback)
				resp := b.do(t, "GET", next.url()+"&"+url.Values{verifier: {value}}.Encode(), nil, "")
				require.Equal(t, 400, resp.status, "응답 %+v", resp)
				require.Contains(t, resp.body, `"invalid_client"`)
			})
		}
		t.Run("같은 브라우저에서 "+verifier+"를 두 번 붙인 새 인가 요청은 400 invalid_client로 답한다", func(t *testing.T) {
			next := newMetadataAuthorization(t, c.id, metadataCallback)
			resp := b.do(t, "GET", next.url()+"&"+verifier+"=v&"+verifier+"=v", nil, "")
			require.Equal(t, 400, resp.status, "응답 %+v", resp)
		})
	}
	for name, extra := range map[string]string{
		"이름의 대소문자가 다른 verifier를 붙인": "&Login_Verifier=v",
		"탭이 붙은 prompt login을 담은":    "&prompt=login%09",
		"읽을 수 없는 항목에 verifier를 담은":  "&login_verifier=v;x=1",
	} {
		t.Run("같은 브라우저에서 "+name+" 새 인가 요청의 로그인 요청은 skip이 아니다", func(t *testing.T) {
			next := newMetadataAuthorization(t, c.id, metadataCallback)
			challenge := locationQuery(t, redirected(t, b, next.url()+extra)).Get("login_challenge")
			require.NotEmpty(t, challenge)
			require.Equal(t, false, hydraRequest(t, "login", challenge)["skip"])
		})
	}
	t.Run("본문으로 client_id를 보낸 POST 인가 요청은 400 invalid_client로 답한다", func(t *testing.T) {
		u, err := url.Parse(newMetadataAuthorization(t, c.id, metadataCallback).url())
		require.NoError(t, err)
		resp := b.do(t, "POST", envoyURL+u.Path, http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}, u.RawQuery)
		require.Equal(t, 400, resp.status, "응답 %+v", resp)
		require.Contains(t, resp.body, `"invalid_client"`)
	})
}
