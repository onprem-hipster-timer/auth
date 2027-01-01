//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithFeaturesHydraClientIDMetadataLocalhostDocument(t *testing.T) {
	doc, err := os.ReadFile("../internal/clientid/testdata/claude-code.json")
	require.NoError(t, err)
	c := &metadataClient{id: "https://claude.ai/oauth/claude-code-client-metadata", host: "claude.ai"}
	c.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(doc)
	}))
	t.Cleanup(c.server.Close)
	startClientIDPolicy(t, c)
	_, subject := newNamedMember(t, "회원")

	for _, redirectURI := range []string{"http://localhost:49876/callback", "http://127.0.0.1:49876/callback", "http://localhost/callback"} {
		t.Run("localhost와 127.0.0.1을 포트 없이 적은 문서의 클라이언트는 "+redirectURI+"로 인가 코드를 받고 토큰을 받아 갱신한다", func(t *testing.T) {
			a := newMetadataAuthorization(t, c.id, redirectURI)
			a.exchangeAndRefresh(t, codeOf(t, a.location(t, newBrowser(t), subject), redirectURI))
		})
	}
	t.Run("문서에 127.0.0.1 표기가 이미 있으면 Hydra에 적은 그대로 등록된다", func(t *testing.T) {
		registered, _, ok := registeredClient(t, c.id)
		require.True(t, ok)
		require.Equal(t, []string{"http://localhost/callback", "http://127.0.0.1/callback"}, registered)
	})
}

func TestEnvoyWithFeaturesHydraClientIDMetadataLocalhost(t *testing.T) {
	const sent = "http://localhost:50001/callback"
	c := newMetadataClient(t, "localhost.example.com", "http://localhost/callback", "http://localhost:3118/fixed")
	startClientIDPolicy(t, c)
	_, subject := newNamedMember(t, "회원")

	t.Run("포트 없는 localhost 주소만 적은 문서의 클라이언트는 포트를 붙인 주소로 인가 코드를 받고 토큰을 받아 갱신한다", func(t *testing.T) {
		a := newMetadataAuthorization(t, c.id, sent)
		a.exchangeAndRefresh(t, codeOf(t, a.location(t, newBrowser(t), subject), sent))
		registered, _, ok := registeredClient(t, c.id)
		require.True(t, ok)
		require.Equal(t, []string{"http://localhost/callback", "http://localhost:3118/fixed", "http://127.0.0.1/callback"}, registered)
	})
	t.Run("response_mode가 fragment인 인가 응답도 클라이언트가 보낸 localhost 주소로 돌아온다", func(t *testing.T) {
		a := newMetadataAuthorization(t, c.id, sent)
		resp := authorizationReply(t, newBrowser(t), a.url()+"&response_mode=fragment", subject)
		require.Equal(t, 303, resp.status, "인가 응답 %s", resp.body)
		require.Regexp(t, `^http://localhost:50001/callback#.*code=`, resp.header.Get("Location"))
	})
	t.Run("요청할 수 없는 scope를 담은 인가 요청의 오류도 클라이언트가 보낸 localhost 주소로 돌아온다", func(t *testing.T) {
		a := newMetadataAuthorization(t, c.id, sent)
		a.scope = "unknown"
		resp := newBrowser(t).do(t, "GET", a.url(), nil, "")
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		require.Regexp(t, `^http://localhost:50001/callback\?`, resp.header.Get("Location"))
		require.Equal(t, "invalid_scope", locationQuery(t, resp.header.Get("Location")).Get("error"))
	})
	t.Run("인가 요청과 포트가 다른 localhost 주소로 보낸 토큰 요청은 400 invalid_grant로 답한다", func(t *testing.T) {
		a := newMetadataAuthorization(t, c.id, sent)
		form := a.tokenForm(codeOf(t, a.location(t, newBrowser(t), subject), sent))
		form.Set("redirect_uri", "http://localhost:50002/callback")
		resp := tokenRequest(t, form)
		require.Equal(t, 400, resp.status, "토큰 응답: %s", resp.body)
		require.Contains(t, resp.body, `"invalid_grant"`)
	})
	t.Run("포트를 적은 localhost 주소는 같은 포트로 보낸 인가 요청만 받는다", func(t *testing.T) {
		a := newMetadataAuthorization(t, c.id, "http://localhost:3118/fixed")
		a.exchangeAndRefresh(t, codeOf(t, a.location(t, newBrowser(t), subject), a.redirectURI))
		for _, other := range []string{"http://localhost:3119/fixed", "http://localhost/fixed"} {
			requireHydraError(t, newBrowser(t).do(t, "GET", newMetadataAuthorization(t, c.id, other).url(), nil, ""), "redirect_uri")
		}
	})
	t.Run("문서와 경로가 다른 localhost 주소의 인가 요청은 Hydra가 오류 화면으로 보낸다", func(t *testing.T) {
		a := newMetadataAuthorization(t, c.id, "http://localhost:50001/other")
		requireHydraError(t, newBrowser(t).do(t, "GET", a.url(), nil, ""), "redirect_uri")
	})
	for name, extra := range map[string]url.Values{
		"response_mode가 form_post인":                {"response_mode": {"form_post"}},
		"localhost 주소에 loopback_redirect_host를 더한": {"loopback_redirect_host": {"localhost"}},
	} {
		t.Run(name+" 인가 요청은 400 invalid_client로 답한다", func(t *testing.T) {
			resp := newBrowser(t).do(t, "GET", newMetadataAuthorization(t, c.id, sent).url()+"&"+extra.Encode(), nil, "")
			require.Equal(t, 400, resp.status, "응답: %s", resp.body)
			require.Equal(t, clientIDRefused(400), resp.body)
			require.Empty(t, resp.header.Get("Location"))
		})
	}
	t.Run("포트 없는 localhost 주소만 적은 문서의 클라이언트도 같은 경로의 127.0.0.1 주소로 인가 코드를 받는다", func(t *testing.T) {
		a := newMetadataAuthorization(t, c.id, "http://127.0.0.1:50001/callback")
		a.exchangeAndRefresh(t, codeOf(t, a.location(t, newBrowser(t), subject), a.redirectURI))
	})
}

func TestEnvoyWithFeaturesHydraClientIDMetadataLocalhostWithoutDocument(t *testing.T) {
	c := newMetadataClient(t, "localhost-unavailable.example.com", "http://localhost/callback")
	var forms []url.Values
	t.Run("포트 없는 localhost 주소를 적은 클라이언트가 서로 다른 포트로 인가 코드를 받는다", func(t *testing.T) {
		startClientIDPolicy(t, c)
		_, subject := newNamedMember(t, "회원")
		for _, uri := range []string{"http://localhost:50001/callback", "http://localhost:50002/callback"} {
			a := newMetadataAuthorization(t, c.id, uri)
			code := codeOf(t, a.location(t, newBrowser(t), subject), uri)
			forms = append(forms, a.tokenForm(code))
		}
	})

	t.Run("policy 서비스를 다시 띄운 뒤 문서 주소가 503으로 답해도 두 인가 코드를 모두 토큰으로 바꾼다", func(t *testing.T) {
		require.Len(t, forms, 2)
		var requests atomic.Int64
		listener := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			requests.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		t.Cleanup(listener.Close)
		startClientIDPolicyWith(t, listener.URL)
		for _, form := range forms {
			resp := tokenRequest(t, form)
			require.Equal(t, 200, resp.status, "토큰 응답: %s", resp.body)
			var got tokens
			require.NoError(t, json.Unmarshal([]byte(resp.body), &got))
			require.NotEmpty(t, got.AccessToken)
		}
		require.EqualValues(t, 1, requests.Load())
	})
}
