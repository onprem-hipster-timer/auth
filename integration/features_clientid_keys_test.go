//go:build integration

package integration

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientidtest"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// publish는 c의 키 집합을 key의 공개 키와 extra로 바꾼다.
func (c *metadataClient) publish(t *testing.T, key *signer, extra ...any) {
	t.Helper()
	var set struct {
		Keys []any `json:"keys"`
	}
	require.NoError(t, json.Unmarshal(key.jwks(), &set))
	set.Keys = append(set.Keys, extra...)
	body, err := json.Marshal(set)
	require.NoError(t, err)
	c.keys.Store(&body)
}

// resync는 문서와 키를 기억하지 않는 새 Service로 c의 문서와 키 집합을 읽어 실제 Hydra의 클라이언트를 맞춘다.
func (c *metadataClient) resync(t *testing.T) {
	t.Helper()
	settings, err := clientconfig.FromEnv()
	require.NoError(t, err)
	settings.Resources = []string{mcpResource}
	admin := "http://127.0.0.1:" + strconv.Itoa(layout.HydraAdminPort)
	service := oauthflow.New(clientidtest.Options(t, c.server, c.host), admin, settings)
	u, err := url.Parse(newMetadataAuthorization(t, c.id, metadataCallback).url())
	require.NoError(t, err)
	_, err = service.Authorize(t.Context(), u.RequestURI())
	require.NoError(t, err)
}

// registered는 Hydra에 있는 c의 클라이언트다.
func (c *metadataClient) registered(t *testing.T) map[string]any {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", hydraClients+"/"+url.PathEscape(c.id), nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, 200, resp.StatusCode)
	var got map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
	return got
}

// signed는 form에 key로 서명한 c의 client_assertion을 더한다.
func (c *metadataClient) signed(t *testing.T, key *signer, form url.Values) url.Values {
	t.Helper()
	form.Set("client_assertion_type", "urn:ietf:params:oauth:client-assertion-type:jwt-bearer")
	form.Set("client_assertion", key.token(t, map[string]any{
		"iss": c.id, "sub": c.id, "aud": testIssuer + "oauth2/token", "jti": rand.Text(),
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
	}))
	return form
}

func TestEnvoyWithFeaturesHydraClientIDMetadataPrivateKeyJWT(t *testing.T) {
	c := newMetadataClient(t, "private-key.example.com", metadataCallback)
	c.extra = `,"token_endpoint_auth_method":"private_key_jwt","token_endpoint_auth_signing_alg":"ES256",` +
		`"jwks_uri":"https://` + c.host + keysPath + `"`
	first, second := newSigner(t, "first"), newSigner(t, "second")
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	extraKeys := []any{
		map[string]any{"kty": "RSA", "use": "sig", "kid": "rsa", "n": b64.EncodeToString(rsaKey.N.Bytes()), "e": "AQAB", "x5t": "AA"},
		map[string]any{"kty": "OKP", "crv": "Ed25519", "use": "sig", "x": b64.EncodeToString(make([]byte, 32))},
	}
	c.publish(t, first, extraKeys...)
	startClientIDPolicy(t, c)
	_, subject := newNamedMember(t, "회원")
	redeem := func(t *testing.T, key *signer) reply {
		t.Helper()
		a := newMetadataAuthorization(t, c.id, metadataCallback)
		code := codeOf(t, a.location(t, newBrowser(t), subject), metadataCallback)
		return tokenRequest(t, c.signed(t, key, a.tokenForm(code)))
	}

	t.Run("게시한 키로 서명한 클라이언트는 토큰을 받아 갱신하고 키 집합은 policy 서비스가 한 번만 요청한다", func(t *testing.T) {
		resp := redeem(t, first)
		require.Equal(t, 200, resp.status, "토큰 응답: %s", resp.body)
		var got tokens
		require.NoError(t, json.Unmarshal([]byte(resp.body), &got))
		refreshed := tokenRequest(t, c.signed(t, first, url.Values{"grant_type": {"refresh_token"},
			"refresh_token": {got.RefreshToken}, "client_id": {c.id}}))
		require.Equal(t, 200, refreshed.status, "갱신 응답: %s", refreshed.body)
		require.Equal(t, int64(1), c.keysRequests.Load())
	})
	t.Run("Hydra의 클라이언트에는 게시한 키 중 EC와 RSA 키가 있고 jwks_uri가 없다", func(t *testing.T) {
		got := c.registered(t)
		require.Empty(t, got["jwks_uri"])
		keys, _ := got["jwks"].(map[string]any)["keys"].([]any)
		require.Len(t, keys, 2)
		require.Equal(t, "first", keys[0].(map[string]any)["kid"])
		require.Equal(t, "rsa", keys[1].(map[string]any)["kid"])
	})
	t.Run("게시하지 않은 키로 서명한 토큰 요청은 거절되고 Hydra는 키 집합을 요청하지 않는다", func(t *testing.T) {
		require.GreaterOrEqual(t, redeem(t, second).status, 400)
		require.Equal(t, int64(1), c.keysRequests.Load())
	})
	t.Run("키가 같으면 다시 읽어도 Hydra의 클라이언트를 바꾸지 않는다", func(t *testing.T) {
		before := c.registered(t)["updated_at"]
		time.Sleep(1100 * time.Millisecond)
		c.resync(t)
		require.Equal(t, before, c.registered(t)["updated_at"])
	})
	t.Run("키를 바꿔 게시하고 다시 읽으면 새 키로는 토큰을 받고 이전 키로는 받지 못한다", func(t *testing.T) {
		c.publish(t, second)
		c.resync(t)
		resp := redeem(t, second)
		require.Equal(t, 200, resp.status, "토큰 응답: %s", resp.body)
		require.GreaterOrEqual(t, redeem(t, first).status, 400)
	})
}
