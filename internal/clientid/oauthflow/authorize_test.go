package oauthflow_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

// query는 :path의 쿼리 문자열이다.
func query(t *testing.T, path string) url.Values {
	t.Helper()
	_, raw, _ := strings.Cut(path, "?")
	q, err := url.ParseQuery(raw)
	require.NoError(t, err)
	return q
}

// requireRefused는 err가 transient인 *oauthflow.Error인지 확인한다.
func requireRefused(t *testing.T, err error, transient bool) {
	t.Helper()
	var e *oauthflow.Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, transient, e.Transient, "Transient: %v", err)
}

func TestAuthorizeUntouched(t *testing.T) {
	t.Run("client_id가 https 주소가 아닌 요청은 문서를 가져오지 않고 바꾸지 않는다", func(t *testing.T) {
		e := newEnv(t, "https://app.example.com/cb")
		for _, path := range []string{"/oauth2/auth?client_id=c1&redirect_uri=x", "/oauth2/auth?client_id=http%3A%2F%2Fa.example.com%2Fc",
			"/oauth2/auth?client_id=HTTPS%3A%2F%2Fclient.example.com%2Foauth%2Fclient.json", "/oauth2/auth", "/oauth2/auth?%zz"} {
			a, err := e.service.Authorize(t.Context(), path)
			require.NoError(t, err, path)
			assert.Equal(t, oauthflow.Authorization{}, a, path)
		}
		assert.Zero(t, e.doc.count())
		assert.Empty(t, e.hydra.took())
	})
	t.Run("문서에 있는 https redirect_uri의 요청은 redirect_uri를 바꾸지 않고 넘기며 Hydra에 같은 공개 클라이언트를 만든다", func(t *testing.T) {
		e := newEnv(t, "https://app.example.com/cb", "http://localhost:3118/callback", "http://127.0.0.1/callback")
		a, err := e.service.Authorize(t.Context(), authPath("https://app.example.com/cb"))
		require.NoError(t, err)
		assert.Equal(t, "https://app.example.com/cb", query(t, a.Path).Get("redirect_uri"))
		assert.Empty(t, a.HydraRedirectURI)
		assert.Equal(t, []string{"GET " + docURL, "POST " + docURL}, e.hydra.took())
		assert.Equal(t, map[string]any{
			"client_id": docURL, "client_name": "예시 앱", "owner": oauthflow.Owner,
			"redirect_uris":  []any{"https://app.example.com/cb", "http://127.0.0.1/callback"},
			"grant_types":    []any{"authorization_code", "refresh_token"},
			"response_types": []any{"code"}, "token_endpoint_auth_method": "none", "scope": "mcp:read mcp:write offline_access",
			"metadata": map[string]any{oauthflow.MetadataNewDomain: oauthflow.NewDomainUnknown},
		}, e.hydra.stored())
	})
	t.Run("127.0.0.1 표기의 루프백 redirect_uri는 포트가 달라도 바꾸지 않고 넘긴다", func(t *testing.T) {
		e := newEnv(t, "http://127.0.0.1/callback")
		a, err := e.service.Authorize(t.Context(), authPath("http://127.0.0.1:49152/callback"))
		require.NoError(t, err)
		assert.Equal(t, "http://127.0.0.1:49152/callback", query(t, a.Path).Get("redirect_uri"))
		assert.False(t, query(t, a.Path).Has(oauthflow.HostParam))
		assert.Empty(t, a.HydraRedirectURI)
	})
}

func TestAuthorizePrompt(t *testing.T) {
	e := newEnv(t, "https://app.example.com/cb", "http://localhost/callback")
	for sent, want := range map[string]string{
		"": "login", "login": "login", "consent": "consent login", "none": "none login",
		"select_account": "select_account login", "consent login": "consent login", " login ": " login ",
	} {
		t.Run("처음 요청의 prompt "+strconv.Quote(sent)+"는 "+strconv.Quote(want)+"로 넘긴다", func(t *testing.T) {
			path := authPath("https://app.example.com/cb")
			if sent != "" {
				path = authPath("https://app.example.com/cb", "prompt", sent)
			}
			a, err := e.service.Authorize(t.Context(), path)
			require.NoError(t, err)
			assert.Equal(t, []string{want}, query(t, a.Path)["prompt"])
		})
	}
	t.Run("처음 요청에 prompt가 둘이면 첫 값에 login을 더한 하나로 넘긴다", func(t *testing.T) {
		a, err := e.service.Authorize(t.Context(), authPath("https://app.example.com/cb", "prompt", "consent", "prompt", "none"))
		require.NoError(t, err)
		assert.Equal(t, []string{"consent login"}, query(t, a.Path)["prompt"])
	})
	t.Run("루프백 표기를 바꾸는 처음 요청에도 login을 더한다", func(t *testing.T) {
		a, err := e.service.Authorize(t.Context(), authPath("http://localhost:5000/callback"))
		require.NoError(t, err)
		assert.Equal(t, "login", query(t, a.Path).Get("prompt"))
		assert.Equal(t, "localhost", query(t, a.Path).Get(oauthflow.HostParam))
	})
	t.Run("로그인과 인가 뒤 다시 보낸 요청은 prompt를 바꾸지 않는다", func(t *testing.T) {
		for _, verifier := range []string{"login_verifier", "consent_verifier"} {
			a, err := e.service.Authorize(t.Context(), authPath("https://app.example.com/cb", verifier, "v", "prompt", "login"))
			require.NoError(t, err)
			assert.Empty(t, a.Path, verifier)
		}
	})
}

func TestAuthorizeLoopback(t *testing.T) {
	for _, host := range []string{"localhost", "[::1]"} {
		t.Run(host+" 표기의 redirect_uri는 127.0.0.1 표기로 바꿔 넘기고 원래 표기를 매개변수로 더한다", func(t *testing.T) {
			e := newEnv(t, "http://"+host+":3118/callback")
			a, err := e.service.Authorize(t.Context(), authPath("http://"+host+":49152/callback", "scope", "openid"))
			require.NoError(t, err)
			q := query(t, a.Path)
			assert.True(t, strings.HasPrefix(a.Path, "/oauth2/auth?"))
			assert.Equal(t, "http://127.0.0.1:49152/callback", q.Get("redirect_uri"))
			assert.Equal(t, host, q.Get(oauthflow.HostParam))
			assert.Equal(t, []string{docURL, "code", "s", "openid"}, []string{q.Get("client_id"), q.Get("response_type"), q.Get("state"), q.Get("scope")})
			assert.Equal(t, "http://127.0.0.1:49152/callback", a.HydraRedirectURI)
			assert.Equal(t, "http://"+host+":49152/callback", a.RedirectURI)
			assert.Equal(t, []any{"http://127.0.0.1/callback"}, e.hydra.stored()["redirect_uris"])
		})
	}
	t.Run("처음 요청에 클라이언트가 보낸 표기 매개변수는 빼고 넘긴다", func(t *testing.T) {
		e := newEnv(t, "https://app.example.com/cb", "http://localhost/callback")
		a, err := e.service.Authorize(t.Context(), authPath("https://app.example.com/cb", oauthflow.HostParam, "localhost"))
		require.NoError(t, err)
		assert.False(t, query(t, a.Path).Has(oauthflow.HostParam))
		assert.Equal(t, "https://app.example.com/cb", query(t, a.Path).Get("redirect_uri"))
		assert.Empty(t, a.HydraRedirectURI)
	})
	t.Run("다시 보낸 요청은 바꾸지 않고 인가 응답 주소를 원래 표기로 되돌린다", func(t *testing.T) {
		e := newEnv(t, "http://localhost:3118/callback")
		for _, verifier := range []string{"login_verifier", "consent_verifier"} {
			a, err := e.service.Authorize(t.Context(), authPath("http://127.0.0.1:49152/callback", verifier, "v", oauthflow.HostParam, "localhost"))
			require.NoError(t, err)
			assert.Equal(t, oauthflow.Authorization{HydraRedirectURI: "http://127.0.0.1:49152/callback",
				RedirectURI: "http://localhost:49152/callback"}, a)
		}
	})
	t.Run("표기 매개변수가 없는 다시 보낸 요청은 되돌리지 않는다", func(t *testing.T) {
		e := newEnv(t, "http://127.0.0.1/callback")
		a, err := e.service.Authorize(t.Context(), authPath("http://127.0.0.1:49152/callback", "consent_verifier", "v"))
		require.NoError(t, err)
		assert.Equal(t, oauthflow.Authorization{}, a)
	})
}

func TestAuthorizeRefused(t *testing.T) {
	e := newEnv(t, "https://app.example.com/cb", "http://localhost/callback")
	for name, path := range map[string]string{
		"문서에 없는 redirect_uri":             authPath("https://app.example.com/other"),
		"문서와 호스트 표기가 다른 루프백 redirect_uri": authPath("http://[::1]:5000/callback"),
		"redirect_uri가 없는 요청":             "/oauth2/auth?client_id=" + url.QueryEscape(docURL),
		"redirect_uri가 둘인 요청":             authPath("https://app.example.com/cb", "redirect_uri", "https://app.example.com/cb"),
		"client_id가 둘인 요청":                authPath("https://app.example.com/cb", "client_id", "c1"),
		"표기 매개변수가 둘인 요청": authPath("https://app.example.com/cb", oauthflow.HostParam, "localhost",
			oauthflow.HostParam, "localhost"),
		"다시 보낸 요청의 받지 않는 표기 매개변수": authPath("http://127.0.0.1:5000/callback", "consent_verifier", "v",
			oauthflow.HostParam, "example.com"),
		"다시 보낸 요청의 문서와 다른 표기 매개변수": authPath("http://127.0.0.1:5000/callback", "consent_verifier", "v",
			oauthflow.HostParam, "[::1]"),
		"다시 보낸 요청의 127.0.0.1이 아닌 redirect_uri와 표기 매개변수": authPath("http://localhost:5000/callback",
			"login_verifier", "v", oauthflow.HostParam, "localhost"),
		"request가 있는 요청":       authPath("https://app.example.com/cb", "request", "e30.e30."),
		"request_uri가 있는 요청":   authPath("https://app.example.com/cb", "request_uri", "https://app.example.com/r.jwt"),
		"표기를 바꾸는 form_post 요청": authPath("http://localhost:5000/callback", "response_mode", "form_post"),
	} {
		t.Run(name+"은 넘기지 않는다", func(t *testing.T) {
			_, err := e.service.Authorize(t.Context(), path)
			requireRefused(t, err, false)
		})
	}
	t.Run("https redirect_uri의 form_post 요청은 넘긴다", func(t *testing.T) {
		_, err := e.service.Authorize(t.Context(), authPath("https://app.example.com/cb", "response_mode", "form_post"))
		require.NoError(t, err)
	})
}
