package oauthflow_test

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

// requireRefused는 err가 transient인 *oauthflow.Error인지 확인한다.
func requireRefused(t *testing.T, err error, transient bool) {
	t.Helper()
	var e *oauthflow.Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, transient, e.Transient, "Transient: %v", err)
}

func TestAuthorize(t *testing.T) {
	t.Run("client_id가 https 주소가 아닌 요청은 문서를 가져오지 않고 받는다", func(t *testing.T) {
		e := newEnv(t, "https://app.example.com/cb")
		for _, path := range []string{"/oauth2/auth?client_id=c1&redirect_uri=x", "/oauth2/auth?client_id=http%3A%2F%2Fa.example.com%2Fc",
			"/oauth2/auth?client_id=HTTPS%3A%2F%2Fclient.example.com%2Foauth%2Fclient.json", "/oauth2/auth", "/oauth2/auth?%zz"} {
			a, err := e.service.Authorize(t.Context(), path)
			require.NoError(t, err, path)
			assert.Zero(t, a, path)
		}
		assert.Zero(t, e.doc.count())
		assert.Empty(t, e.hydra.took())
	})
	t.Run("client_id가 https 주소인 요청은 문서의 redirect URI를 글자 그대로 등록한 공개 클라이언트를 Hydra에 만든다", func(t *testing.T) {
		uris := []string{"https://app.example.com/cb", "http://localhost:3118/callback", "http://localhost:3119/callback",
			"http://127.0.0.1/callback", "http://127.0.0.1:49152/callback", "http://[::1]:49152/callback"}
		e := newEnv(t, uris...)
		a, err := e.service.Authorize(t.Context(), authPath(uris[0]))
		require.NoError(t, err)
		assert.Zero(t, a)
		assert.Equal(t, []string{"GET " + docURL, "POST " + docURL}, e.hydra.took())
		assert.Equal(t, map[string]any{
			"client_id": docURL, "client_name": "예시 앱", "owner": oauthflow.Owner,
			"redirect_uris":  []any{uris[0], uris[1], uris[2], uris[3], uris[4], uris[5]},
			"grant_types":    []any{"authorization_code", "refresh_token"},
			"response_types": []any{"code"}, "token_endpoint_auth_method": "none", "scope": "mcp:read mcp:write offline_access offline openid",
			"metadata": map[string]any{oauthflow.MetadataNewDomain: oauthflow.NewDomainUnknown,
				lastReadKey: e.hydra.stored()["metadata"].(map[string]any)[lastReadKey]},
		}, e.hydra.stored())
	})
}

func TestAuthorizeRefused(t *testing.T) {
	e := newEnv(t, "https://app.example.com/cb")
	for name, path := range map[string]string{
		"redirect_uri가 없는 요청":    "/oauth2/auth?client_id=" + url.QueryEscape(docURL),
		"redirect_uri가 비어 있는 요청": authPath(""),
		"redirect_uri가 둘인 요청":    authPath("https://app.example.com/cb", "redirect_uri", "https://app.example.com/cb"),
		"client_id가 둘인 요청":       authPath("https://app.example.com/cb", "client_id", "c1"),
		"request가 있는 요청":         authPath("https://app.example.com/cb", "request", "e30.e30."),
		"request_uri가 있는 요청":     authPath("https://app.example.com/cb", "request_uri", "https://app.example.com/r.jwt"),
	} {
		t.Run(name+"은 넘기지 않는다", func(t *testing.T) {
			_, err := e.service.Authorize(t.Context(), path)
			requireRefused(t, err, false)
		})
	}
}

func TestAuthorizeLocalhost(t *testing.T) {
	const sent = "http://localhost:49152/callback"
	e := newEnv(t, "http://localhost/callback", "http://localhost:3118/fixed")
	t.Run("포트 없는 localhost 주소를 적은 문서의 클라이언트는 127.0.0.1 표기를 더해 등록하고 요청도 그 표기로 넘긴다", func(t *testing.T) {
		a, err := e.service.Authorize(t.Context(), authPath(sent))
		require.NoError(t, err)
		assert.Equal(t, authPath("http://127.0.0.1:49152/callback", "loopback_redirect_host", "localhost"), a.Path)
		assert.Equal(t, sent+"?code=c", a.Location("http://127.0.0.1:49152/callback?code=c"))
		assert.Equal(t, []any{"http://localhost/callback", "http://localhost:3118/fixed", "http://127.0.0.1/callback"},
			e.hydra.stored()["redirect_uris"])
	})
	t.Run("표기를 바꾸는 요청의 response_mode가 form_post이거나 표기 매개변수가 맞지 않으면 넘기지 않는다", func(t *testing.T) {
		for _, path := range []string{authPath(sent, "response_mode", "form_post"), authPath(sent, "loopback_redirect_host", "localhost")} {
			_, err := e.service.Authorize(t.Context(), path)
			requireRefused(t, err, false)
		}
	})
}
