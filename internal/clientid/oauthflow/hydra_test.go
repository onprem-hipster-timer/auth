package oauthflow_test

import (
	"crypto/elliptic"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientidtest"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

const (
	keysHost = "keys.example.com"
	keysURL  = "https://" + keysHost + "/jwks.json"
)

// jwk는 kid가 kid인 P-256 공개 키의 JSON 객체다. 점은 곡선의 기준점이다.
func jwk(kid string) string {
	p := elliptic.P256().Params()
	x, y := base64.RawURLEncoding.EncodeToString(p.Gx.Bytes()), base64.RawURLEncoding.EncodeToString(p.Gy.Bytes())
	return `{"kty":"EC","crv":"P-256","use":"sig","alg":"ES256","kid":"` + kid + `","x":"` + x + `","y":"` + y + `"}`
}

// keySet은 kids의 공개 키를 담은 키 집합이다.
func keySet(kids ...string) string {
	keys := make([]string, len(kids))
	for i, kid := range kids {
		keys[i] = jwk(kid)
	}
	return `{"keys":[` + strings.Join(keys, ",") + `]}`
}

// requireKeys는 Hydra 클라이언트에 kids의 공개 키가 그대로 있고 jwks_uri가 없는지 확인한다.
func requireKeys(t *testing.T, e *env, kids ...string) {
	t.Helper()
	got, err := json.Marshal(e.hydra.stored()["jwks"])
	require.NoError(t, err)
	require.JSONEq(t, keySet(kids...), string(got))
	require.NotContains(t, e.hydra.stored(), "jwks_uri")
}

// keyDocument는 none과 private_key_jwt를 지원하고 키가 keysURI에 있는 문서다.
func keyDocument(keysURI string) string {
	return `{"client_id":"` + docURL + `","redirect_uris":["` + callback + `"],` +
		`"token_endpoint_auth_methods_supported":["none","private_key_jwt"],` +
		`"token_endpoint_auth_signing_alg":"ES256","jwks_uri":"` + keysURI + `"}`
}

// newKeyEnv는 keyDocument와 키 k1을 담은 키 집합으로 답하는 문서 서버로 Service를 띄운다.
func newKeyEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t, callback)
	e.doc.set(200, keyDocument(keysURL), "max-age=300")
	e.doc.setKeys(200, keySet("k1"), "max-age=300")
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
	t.Run("private_key_jwt를 지원하는 문서는 Hydra에 jwks_uri에서 받은 키와 서명 알고리즘을 담은 private_key_jwt 클라이언트를 만든다", func(t *testing.T) {
		e := newKeyEnv(t)
		_, err := e.service.Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		stored := e.hydra.stored()
		assert.Equal(t, "private_key_jwt", stored["token_endpoint_auth_method"])
		assert.Equal(t, "ES256", stored["token_endpoint_auth_signing_alg"])
		requireKeys(t, e, "k1")
		assert.Equal(t, []int{1, 1}, []int{e.doc.count(), e.doc.keysCount()})
	})
	t.Run("문서와 키가 같으면 다시 시작한 Service는 Hydra 클라이언트를 바꾸지 않는다", func(t *testing.T) {
		e := newKeyEnv(t)
		_, err := e.service.Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		e.hydra.took()
		_, err = restarted(t, e).Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		assert.Equal(t, []string{"GET " + docURL}, e.hydra.took())
	})
	t.Run("none으로 만든 클라이언트의 문서가 private_key_jwt를 지원하게 되면 Hydra 클라이언트를 private_key_jwt로 바꾼다", func(t *testing.T) {
		e := newEnv(t, callback)
		_, err := e.service.Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		require.Equal(t, "none", e.hydra.stored()["token_endpoint_auth_method"])
		e.doc.set(200, keyDocument(keysURL), "max-age=300")
		e.doc.setKeys(200, keySet("k1"), "max-age=300")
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

func TestAuthorizeKeys(t *testing.T) {
	// again은 키 집합 body를 새로 읽는 인가 요청을 보내고 그동안 Hydra가 받은 요청을 돌려준다
	again := func(t *testing.T, e *env, body string) []string {
		t.Helper()
		_, err := e.service.Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		e.hydra.took()
		e.doc.setKeys(200, body, "max-age=300")
		service := restarted(t, e)
		for range 2 {
			_, err = service.Authorize(t.Context(), keyPath)
			require.NoError(t, err)
		}
		return e.hydra.took()
	}
	t.Run("jwks_uri의 키가 바뀌면 Hydra 클라이언트의 키를 한 번 바꾼다", func(t *testing.T) {
		e := newKeyEnv(t)
		assert.Equal(t, []string{"GET " + docURL, "PUT " + docURL}, again(t, e, keySet("k2", "k1")))
		requireKeys(t, e, "k2", "k1")
	})
	t.Run("공개 값이 같고 다른 멤버만 바뀐 키 집합은 Hydra 클라이언트를 바꾸지 않는다", func(t *testing.T) {
		e := newKeyEnv(t)
		body := `{"extra":{"a":[1]},"keys":[{"kty":"OKP"},{"x5t":"AA",` + jwk("k1")[1:] + `]}`
		assert.Equal(t, []string{"GET " + docURL}, again(t, e, body))
		requireKeys(t, e, "k1")
	})
	t.Run("Hydra 클라이언트에 jwks_uri가 있으면 지우고 받은 키를 넣는다", func(t *testing.T) {
		e := newKeyEnv(t)
		_, err := e.service.Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		delete(e.hydra.stored(), "jwks")
		e.hydra.stored()["jwks_uri"] = keysURL
		_, err = restarted(t, e).Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		requireKeys(t, e, "k1")
	})
	t.Run("private_key_jwt이던 문서가 none으로 바뀌면 Hydra 클라이언트의 키를 지우고 키 집합을 받지 않는다", func(t *testing.T) {
		e := newKeyEnv(t)
		_, err := e.service.Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		e.doc.set(200, document(callback), "max-age=300")
		_, err = restarted(t, e).Authorize(t.Context(), keyPath)
		require.NoError(t, err)
		assert.NotContains(t, e.hydra.stored(), "jwks")
		assert.Equal(t, 1, e.doc.keysCount())
	})
}

func TestAuthorizeKeysFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		status    int
		body      string
		transient bool
	}{
		"500으로 답하면 다시 시도할 수 있는 실패다":         {500, keySet("k1"), true},
		"404로 답하면 다시 시도할 수 없는 실패다":          {404, keySet("k1"), false},
		"302로 답하면 다시 시도할 수 없는 실패다":          {302, keySet("k1"), false},
		"빈 키 집합으로 답하면 다시 시도할 수 없는 실패다":      {200, `{"keys":[]}`, false},
		"d가 있는 키를 함께 답하면 다시 시도할 수 없는 실패다":   {200, `{"keys":[` + jwk("k1") + `,{"d":"AA",` + jwk("k2")[1:] + `]}`, false},
		"JSON이 아닌 본문으로 답하면 다시 시도할 수 없는 실패다": {200, "<html>", false},
	} {
		t.Run("jwks_uri가 "+name, func(t *testing.T) {
			e := newKeyEnv(t)
			e.doc.setKeys(tc.status, tc.body, "max-age=300")
			_, err := e.service.Authorize(t.Context(), keyPath)
			requireRefused(t, err, tc.transient)
			assert.Contains(t, err.Error(), keysURL)
			assert.Empty(t, e.hydra.took())
			e.doc.setKeys(200, keySet("k1"), "max-age=300")
			_, err = e.service.Authorize(t.Context(), keyPath)
			require.NoError(t, err, "실패를 기억하지 않는다")
		})
	}
}
