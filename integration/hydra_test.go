//go:build integration

package integration

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	"github.com/onprem-hipster-timer/auth/internal/adapter/mailhook"
	"github.com/onprem-hipster-timer/auth/internal/adapter/ratelimit"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/extproc"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// hydraClients는 Hydra 관리 API의 OAuth 2.0 클라이언트 주소다.
var hydraClients = "http://127.0.0.1:" + strconv.Itoa(layout.HydraAdminPort) + "/admin/clients"

// newCredentialsClient는 Hydra 관리 API로 client_credentials 클라이언트를 만들고 id와 secret을 반환한다.
func newCredentialsClient(t *testing.T) (id, secret string) {
	t.Helper()
	return newHydraClient(t, `{"grant_types":["client_credentials"],"token_endpoint_auth_method":"client_secret_post"}`)
}

// newHydraClient는 Hydra 관리 API로 body의 OAuth 2.0 클라이언트를 만들고 id와 secret을 반환한다.
func newHydraClient(t *testing.T, body string) (id, secret string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "POST", hydraClients, strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	var created struct {
		ID     string `json:"client_id"`
		Secret string `json:"client_secret"`
	}
	require.Equal(t, 201, resp.StatusCode, "클라이언트 생성 응답")
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&created), "클라이언트 생성 응답")
	require.NotEmpty(t, created.ID, "클라이언트 생성 응답")
	require.NotEmpty(t, created.Secret, "클라이언트 생성 응답")
	return created.ID, created.Secret
}

// verifyRS256은 token의 RS256 서명을 keys 중 kid가 같은 RSA 키로 검증하고 payload를 out에 읽는다.
func verifyRS256(token string, keys []map[string]any, out any) error {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return errors.New("JWT 형식이 아님: " + token)
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := decodeSegment(parts[0], &header); err != nil || header.Alg != "RS256" || header.Kid == "" {
		return errors.New("헤더 " + parts[0])
	}
	var key map[string]any
	for _, k := range keys {
		if k["kid"] == header.Kid {
			key = k
		}
	}
	if key == nil || key["kty"] != "RSA" {
		return errors.New("게시된 키에 kid " + header.Kid + "의 RSA 키가 없음")
	}
	n, errN := base64.RawURLEncoding.DecodeString(key["n"].(string))
	e, errE := base64.RawURLEncoding.DecodeString(key["e"].(string))
	signature, errS := base64.RawURLEncoding.DecodeString(parts[2])
	if err := errors.Join(errN, errE, errS); err != nil {
		return err
	}
	public := &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(public, crypto.SHA256, digest[:], signature); err != nil {
		return err
	}
	return decodeSegment(parts[1], out)
}

// startHydraPolicy는 규칙을 켜지 않은 policy 서비스를 띄우고 그 gRPC 서버를 반환한다. 테스트가 끝나면 멈춘다.
func startHydraPolicy(t *testing.T) *grpc.Server {
	t.Helper()
	policyServer := extproc.NewGRPCServer(&extproc.Server{Courier: &mailhook.Hook{}, Rules: policy.Rules{Counter: ratelimit.NewMemoryStore(), Limits: policy.DefaultLimits}})
	policyListener := listen(t, layout.PolicyPort)
	go func() { _ = policyServer.Serve(policyListener) }()
	t.Cleanup(policyServer.Stop)
	return policyServer
}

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

// hydraCallback은 인증 코드 플로우 클라이언트의 redirect_uri다. 이 주소에서 응답하는 서버는 없고 Location에서 code만 읽는다.
const hydraCallback = "http://127.0.0.1:9/callback"

// hydraAccept는 Hydra 관리 API의 로그인·승인 요청(kind는 login 또는 consent)을 body로 수락하고 redirect_to를 반환한다.
func hydraAccept(t *testing.T, kind, challenge, body string) string {
	t.Helper()
	address := "http://127.0.0.1:" + strconv.Itoa(layout.HydraAdminPort) + "/admin/oauth2/auth/requests/" + kind + "/accept?" +
		url.Values{kind + "_challenge": {challenge}}.Encode()
	req, err := http.NewRequestWithContext(t.Context(), "PUT", address, strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	var accepted struct {
		RedirectTo string `json:"redirect_to"`
	}
	require.Equal(t, 200, resp.StatusCode, "%s 수락 응답", kind)
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&accepted), "%s 수락 응답", kind)
	require.NotEmpty(t, accepted.RedirectTo, "%s 수락 응답", kind)
	return accepted.RedirectTo
}

// redirectQuery는 browser로 address에 GET 요청하고, 리다이렉트 응답의 Location에서 name 쿼리 값을 반환한다.
// address는 Envoy의 주소로 시작해야 한다.
func redirectQuery(t *testing.T, browser *http.Client, address, name string) string {
	t.Helper()
	require.True(t, strings.HasPrefix(address, envoyURL+"/"), "Envoy 주소가 아님: %s", address)
	req, err := http.NewRequestWithContext(t.Context(), "GET", address, nil)
	require.NoError(t, err)
	resp, err := browser.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	location, err := url.Parse(resp.Header.Get("Location"))
	require.Equal(t, 3, resp.StatusCode/100, "%s 응답 %d, Location %q", address, resp.StatusCode, resp.Header.Get("Location"))
	require.NoError(t, err, "%s Location %q", address, resp.Header.Get("Location"))
	require.NotEmpty(t, location.Query().Get(name), "%s Location %q", address, resp.Header.Get("Location"))
	return location.Query().Get(name)
}

// authorizationCodeToken은 인증 코드 플로우로 subject의 액세스 토큰을 받는다. 승인은 session.access_token에 accessToken을
// 담아 수락한다. 로그인·승인 화면 대신 Hydra 관리 API로 수락하고, 단계 사이에 Hydra의 쿠키를 유지한다.
func authorizationCodeToken(t *testing.T, subject string, accessToken map[string]any) string {
	t.Helper()
	id, secret := newHydraClient(t, `{"grant_types":["authorization_code"],"response_types":["code"],`+
		`"redirect_uris":["`+hydraCallback+`"],"token_endpoint_auth_method":"client_secret_post"}`)
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	browser := &http.Client{Jar: jar, CheckRedirect: client.CheckRedirect}
	auth := envoyURL + "/oauth2/auth?" +
		url.Values{"client_id": {id}, "response_type": {"code"}, "redirect_uri": {hydraCallback}, "state": {"state-12345678"}}.Encode()
	login := redirectQuery(t, browser, auth, "login_challenge")
	consent := redirectQuery(t, browser, hydraAccept(t, "login", login, `{"subject":"`+subject+`"}`), "consent_challenge")
	session, err := json.Marshal(map[string]any{"session": map[string]any{"access_token": accessToken}})
	require.NoError(t, err)
	code := redirectQuery(t, browser, hydraAccept(t, "consent", consent, string(session)), "code")
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {hydraCallback},
		"client_id": {id}, "client_secret": {secret}}.Encode()
	resp := send(t, "POST", "/oauth2/token", http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}, form)
	var token struct {
		AccessToken string `json:"access_token"`
	}
	require.NoError(t, resp.err, "토큰 응답: %+v", resp)
	require.Equal(t, 200, resp.status, "토큰 응답: %+v", resp)
	require.NoError(t, json.Unmarshal([]byte(resp.body), &token), "토큰 응답: %+v", resp)
	return token.AccessToken
}

// credentialsToken은 client_credentials로 받은 액세스 토큰이다. audience가 비어 있으면 audience 파라미터를 보내지 않는다.
func credentialsToken(t *testing.T, id, secret, audience string) string {
	t.Helper()
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {id}, "client_secret": {secret}}
	if audience != "" {
		form.Set("audience", audience)
	}
	resp := send(t, "POST", "/oauth2/token", http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}, form.Encode())
	var token struct {
		AccessToken string `json:"access_token"`
	}
	require.NoError(t, resp.err, "토큰 응답: %+v", resp)
	require.Equal(t, 200, resp.status, "토큰 응답: %+v", resp)
	require.NoError(t, json.Unmarshal([]byte(resp.body), &token), "토큰 응답: %+v", resp)
	return token.AccessToken
}

func TestEnvoyWithHydraAccessTokenClaims(t *testing.T) {
	startHydraPolicy(t)
	waitForEnvoy(t, "/health/ready")
	_, keys := discovery(t)

	t.Run("승인 요청 수락의 session.access_token 중 허용한 이름은 액세스 토큰의 최상위 클레임이 되고 나머지는 되지 않는다", func(t *testing.T) {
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

// discovery는 Envoy로 받은 Hydra의 discovery 문서의 issuer와, 그 jwks_uri를 Envoy로 요청해 받은 키다.
func discovery(t *testing.T) (issuer string, keys []map[string]any) {
	t.Helper()
	resp := send(t, "GET", "/.well-known/openid-configuration", http.Header{}, "")
	var config struct {
		Issuer  string `json:"issuer"`
		JWKSURI string `json:"jwks_uri"`
	}
	require.NoError(t, resp.err, "discovery 응답: %+v", resp)
	require.Equal(t, 200, resp.status, "discovery 응답: %+v", resp)
	require.NoError(t, json.Unmarshal([]byte(resp.body), &config), "discovery 응답: %+v", resp)
	require.True(t, strings.HasPrefix(config.JWKSURI, envoyURL+"/"), "discovery 응답: %+v", resp)
	jwks := send(t, "GET", strings.TrimPrefix(config.JWKSURI, envoyURL), http.Header{}, "")
	var set struct {
		Keys []map[string]any `json:"keys"`
	}
	require.NoError(t, jwks.err, "JWKS 응답: %+v", jwks)
	require.Equal(t, 200, jwks.status, "JWKS 응답: %+v", jwks)
	require.NoError(t, json.Unmarshal([]byte(jwks.body), &set), "JWKS 응답: %+v", jwks)
	require.NotEmpty(t, set.Keys, "JWKS 응답: %+v", jwks)
	return config.Issuer, set.Keys
}

func decodeSegment(s string, out any) error {
	data, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}
