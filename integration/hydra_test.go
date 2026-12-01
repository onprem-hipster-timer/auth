//go:build integration

package integration

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithHydra(t *testing.T) {
	startHydraPolicy(t)
	waitForEnvoy(t, "/health/ready")
	waitForEnvoy(t, "/identity/health/ready")

	var config struct {
		Issuer  string `json:"issuer"`
		JWKSURI string `json:"jwks_uri"`
	}
	t.Run("/.well-known/openid-configuration은 Envoy 루트 주소를 issuer로, 그 아래 주소를 jwks_uri로 돌려준다", func(t *testing.T) {
		resp := send(t, "GET", "/.well-known/openid-configuration", http.Header{}, "")
		require.NoError(t, resp.err, "응답: %+v", resp)
		require.Equal(t, 200, resp.status, "응답: %+v", resp)
		require.NoError(t, json.Unmarshal([]byte(resp.body), &config), "응답: %+v", resp)
		require.Equal(t, envoyURL+"/", config.Issuer, "issuer")
		require.Equal(t, envoyURL+"/.well-known/jwks.json", config.JWKSURI, "jwks_uri")
	})

	t.Run("jwks_uri의 경로를 Envoy로 요청하면 서명 키를 하나 이상 돌려준다", func(t *testing.T) {
		resp := send(t, "GET", strings.TrimPrefix(config.JWKSURI, envoyURL), http.Header{}, "")
		var jwks struct {
			Keys []struct {
				Kid string `json:"kid"`
			} `json:"keys"`
		}
		require.NoError(t, resp.err, "응답: %+v", resp)
		require.Equal(t, 200, resp.status, "응답: %+v", resp)
		require.NoError(t, json.Unmarshal([]byte(resp.body), &jwks), "응답: %+v", resp)
		require.NotEmpty(t, jwks.Keys, "응답: %+v", resp)
		require.NotEmpty(t, jwks.Keys[0].Kid, "응답: %+v", resp)
	})

	// 두 서버의 /health/ready는 같은 본문이라, 없는 경로에 답하는 404 본문으로 어느 서버인지 가린다
	// (Hydra는 HTML "404 - Route not found", Kratos는 text/plain "404 page not found")
	servers := []struct {
		name, prefix, notFound string
	}{
		{"Hydra", "", "404 - Route not found"},
		{"Kratos", "/identity", "404 page not found"},
	}
	for _, s := range servers {
		t.Run(s.prefix+"/health/ready는 "+s.name+"가 200으로 답하고, 같은 접두사의 없는 경로에는 "+s.name+"의 404 본문이 온다", func(t *testing.T) {
			ready := send(t, "GET", s.prefix+"/health/ready", http.Header{}, "")
			missing := send(t, "GET", s.prefix+"/no-such-path", http.Header{}, "")
			require.NoError(t, ready.err, "health 응답: %+v", ready)
			require.Equal(t, 200, ready.status, "health 응답: %+v", ready)
			require.Equal(t, `{"status":"ok"}`+"\n", ready.body, "health 응답")
			require.NoError(t, missing.err, "없는 경로 응답: %d %s", missing.status, missing.body)
			require.Equal(t, 404, missing.status, "없는 경로 응답: %s", missing.body)
			require.Contains(t, missing.body, s.notFound, "없는 경로 응답")
		})
	}

	t.Run("/identity/.well-known/openid-configuration은 Kratos에 가서 404다", func(t *testing.T) {
		resp := send(t, "GET", "/identity/.well-known/openid-configuration", http.Header{}, "")
		require.NoError(t, resp.err, "응답: %d %s", resp.status, resp.body)
		require.Equal(t, 404, resp.status, resp.body)
		require.Contains(t, resp.body, "404 page not found")
	})
}

func TestEnvoyWithHydraAccessToken(t *testing.T) {
	startHydraPolicy(t)
	waitForEnvoy(t, "/health/ready")

	t.Run("client_credentials로 받은 액세스 토큰은 jwks_uri에 게시된 키로 서명된 JWT이고 iss는 issuer다", func(t *testing.T) {
		id, secret := newCredentialsClient(t)
		form := url.Values{"grant_type": {"client_credentials"}, "client_id": {id}, "client_secret": {secret}}.Encode()
		resp := send(t, "POST", "/oauth2/token", http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}, form)
		var token struct {
			AccessToken string `json:"access_token"`
		}
		require.NoError(t, resp.err, "토큰 응답: %+v", resp)
		require.Equal(t, 200, resp.status, "토큰 응답: %+v", resp)
		require.NoError(t, json.Unmarshal([]byte(resp.body), &token), "토큰 응답: %+v", resp)
		issuer, keys := discovery(t)
		var claims struct {
			Iss      string `json:"iss"`
			ClientID string `json:"client_id"`
		}
		require.NoError(t, verifyRS256(token.AccessToken, keys, &claims))
		require.Equal(t, issuer, claims.Iss, "iss, client_id %q(클라이언트 %q)", claims.ClientID, id)
		require.Equal(t, id, claims.ClientID, "client_id")
	})
}

func TestEnvoyWithHydraAccessTokenClaims(t *testing.T) {
	startHydraPolicy(t)
	waitForEnvoy(t, "/health/ready")
	_, keys := discovery(t)

	t.Run("인가 요청 수락의 session.access_token 중 허용한 이름은 액세스 토큰의 최상위 클레임이 되고 나머지는 되지 않는다", func(t *testing.T) {
		given := map[string]any{"schema_id": "member", "email": "member@example.com", "email_verified": true, "name": "회원", "plan": "basic"}
		var claims map[string]any
		require.NoError(t, verifyRS256(authorizationCodeToken(t, "identity-1", given), keys, &claims))
		require.Equal(t, "identity-1", claims["sub"], "sub")
		for _, name := range []string{"schema_id", "email", "email_verified", "name"} {
			require.Equal(t, given[name], claims[name], name)
		}
		require.NotContains(t, claims, "plan", "plan이 최상위에 있음")
	})

	t.Run("audience를 허용한 클라이언트가 그 audience로 요청하면 aud에 담기고, audience 없이 요청하면 aud는 빈 배열이다", func(t *testing.T) {
		id, secret := newHydraClient(t, `{"grant_types":["client_credentials"],"token_endpoint_auth_method":"client_secret_post","audience":["app-api"]}`)
		var with, without struct {
			Aud []string `json:"aud"`
		}
		errWith := verifyRS256(credentialsToken(t, id, secret, "app-api"), keys, &with)
		errWithout := verifyRS256(credentialsToken(t, id, secret, ""), keys, &without)
		require.NoError(t, errors.Join(errWith, errWithout))
		require.Contains(t, with.Aud, "app-api", "audience 요청 aud, audience 없는 요청 aud %q", without.Aud)
		require.NotNil(t, without.Aud, "audience 없는 요청 aud")
		require.Empty(t, without.Aud, "audience 없는 요청 aud")
	})
}
