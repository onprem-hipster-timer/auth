package oauthflow_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientidtest"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

const (
	keysURL = "https://" + keysHost + "/jwks.json"
	// hydraKeysURL은 문서의 jwks_uri가 keysURL일 때 Hydra 클라이언트에 등록하는 Envoy 클라이언트 정보 리스너의 주소다.
	hydraKeysURL = "http://127.0.0.1:8083/" + keysHost + "/jwks.json"
)

// keyDocument는 none과 private_key_jwt를 지원하고 키가 keysURI에 있는 문서다.
func keyDocument(keysURI string) string {
	return `{"client_id":"` + docURL + `","redirect_uris":["` + callback + `"],` +
		`"token_endpoint_auth_methods_supported":["none","private_key_jwt"],` +
		`"token_endpoint_auth_signing_alg":"ES256","jwks_uri":"` + keysURI + `"}`
}

// newKeyEnv는 keyDocument로 답하는 문서 서버로 Service를 띄운다.
func newKeyEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t, callback)
	e.doc.set(200, keyDocument(keysURL), "max-age=300")
	return e
}

// keyPath는 PKCE 값을 담은 인가 요청의 :path다.
var keyPath = authPath(callback, "code_challenge", "challenge", "code_challenge_method", "S256")

// restarted는 e의 문서 서버와 Hydra를 쓰는, 문서를 기억하지 않는 새 Service다.
func restarted(t *testing.T, e *env) *oauthflow.Service {
	t.Helper()
	return oauthflow.New(clientidtest.Options(t, e.doc.Server, docHost, keysHost), e.admin, clientconfig.Default())
}

func TestAuthorizePostLogoutRedirectURIs(t *testing.T) {
	const bye = "https://app.example.com/bye"
	logoutDocument := `{"client_id":"` + docURL + `","redirect_uris":["` + callback + `"],"post_logout_redirect_uris":["` + bye + `"]}`
	e := newEnv(t, callback)
	_, err := e.service.Authorize(t.Context(), authPath(callback))
	require.NoError(t, err)
	require.NotContains(t, e.hydra.stored(), "post_logout_redirect_uris")

	t.Run("문서에 로그아웃 후 주소가 생기면 Hydra 클라이언트에 그 주소를 등록한다", func(t *testing.T) {
		e.doc.set(200, logoutDocument, "max-age=300")
		_, err := restarted(t, e).Authorize(t.Context(), authPath(callback))
		require.NoError(t, err)
		assert.Equal(t, []any{bye}, e.hydra.stored()["post_logout_redirect_uris"])
	})
	t.Run("문서에서 로그아웃 후 주소가 빠지면 Hydra 클라이언트에서도 뺀다", func(t *testing.T) {
		e.doc.set(200, document(callback), "max-age=300")
		_, err := restarted(t, e).Authorize(t.Context(), authPath(callback))
		require.NoError(t, err)
		assert.NotContains(t, e.hydra.stored(), "post_logout_redirect_uris")
	})
}

func TestAuthorizePrivateKeyJWT(t *testing.T) {
	t.Run("private_key_jwt를 지원하는 문서는 Hydra에 문서의 jwks_uri를 요청하는 클라이언트 정보 리스너 주소와 서명 알고리즘을 담은 private_key_jwt 클라이언트를 만든다", func(t *testing.T) {
		e := newKeyEnv(t)
		_, err := e.service.Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		stored := e.hydra.stored()
		assert.Equal(t, "private_key_jwt", stored["token_endpoint_auth_method"])
		assert.Equal(t, "ES256", stored["token_endpoint_auth_signing_alg"])
		assert.Equal(t, hydraKeysURL, stored["jwks_uri"])
		assert.Equal(t, 1, e.doc.count(), "문서만 가져온다")
	})
	t.Run("문서가 같으면 다시 시작한 Service는 Hydra 클라이언트를 바꾸지 않는다", func(t *testing.T) {
		e := newKeyEnv(t)
		_, err := e.service.Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		e.hydra.took()
		_, err = restarted(t, e).Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		assert.Equal(t, []string{"GET " + docURL}, e.hydra.took())
	})
	t.Run("문서의 jwks_uri가 바뀌면 Hydra 클라이언트의 jwks_uri를 바꾼다", func(t *testing.T) {
		e := newKeyEnv(t)
		_, err := e.service.Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		e.doc.set(200, keyDocument(keysURL+"2"), "max-age=300")
		_, err = restarted(t, e).Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		assert.Equal(t, hydraKeysURL+"2", e.hydra.stored()["jwks_uri"])
	})
	t.Run("Hydra 클라이언트의 jwks_uri가 클라이언트 정보 리스너의 주소가 아니면 클라이언트 정보 리스너의 주소로 바꾼다", func(t *testing.T) {
		e := newKeyEnv(t)
		_, err := e.service.Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		e.hydra.stored()["jwks_uri"] = keysURL
		e.hydra.took()
		_, err = restarted(t, e).Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		assert.Equal(t, []string{"GET " + docURL, "PUT " + docURL}, e.hydra.took())
		assert.Equal(t, hydraKeysURL, e.hydra.stored()["jwks_uri"])
	})
	t.Run("none으로 만든 클라이언트의 문서가 private_key_jwt를 지원하게 되면 Hydra 클라이언트를 private_key_jwt로 바꾼다", func(t *testing.T) {
		e := newEnv(t, callback)
		_, err := e.service.Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		require.Equal(t, "none", e.hydra.stored()["token_endpoint_auth_method"])
		e.doc.set(200, keyDocument(keysURL), "max-age=300")
		_, err = restarted(t, e).Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		assert.Equal(t, "private_key_jwt", e.hydra.stored()["token_endpoint_auth_method"])
	})
	t.Run("private_key_jwt 클라이언트의 인가 요청에 code_challenge가 없거나 비어 있으면 넘기지 않는다", func(t *testing.T) {
		e := newKeyEnv(t)
		for _, path := range []string{authPath(callback), authPath(callback, "code_challenge", "")} {
			_, err := e.service.Authorize(t.Context(), path)
			requireRefused(t, err, false)
		}
	})
}

func TestAuthorizeKeysHost(t *testing.T) {
	for name, tc := range map[string]struct {
		names     map[string]string
		transient bool
	}{
		"받지 않는 주소로 풀리면 다시 시도할 수 없는 실패다": {map[string]string{docHost: "127.0.0.1", keysHost: "10.0.0.1"}, false},
		"풀리지 않으면 다시 시도할 수 있는 실패다":       {map[string]string{docHost: "127.0.0.1"}, true},
	} {
		t.Run("jwks_uri의 호스트가 "+name+". Hydra 클라이언트를 만들지 않는다", func(t *testing.T) {
			e := newEnvWith(t, func(o *clientid.Options) { o.Resolver = clientidtest.Resolver(tc.names) }, clientconfig.Default(), callback)
			e.doc.set(200, keyDocument(keysURL), "max-age=300")
			_, err := e.service.Authorize(t.Context(), keyPath)
			requireRefused(t, err, tc.transient)
			assert.ErrorContains(t, err, "jwks_uri")
			assert.Empty(t, e.hydra.took())
		})
	}
	t.Run("키를 쓰지 않는 문서는 jwks_uri의 호스트를 묻지 않는다", func(t *testing.T) {
		names := map[string]string{docHost: "127.0.0.1"}
		e := newEnvWith(t, func(o *clientid.Options) { o.Resolver = clientidtest.Resolver(names) }, clientconfig.Default(), callback)
		e.doc.set(200, `{"client_id":"`+docURL+`","redirect_uris":["`+callback+`"],"jwks_uri":"`+keysURL+`"}`, "max-age=300")
		_, err := e.service.Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		assert.NotContains(t, e.hydra.stored(), "jwks_uri")
	})
}
