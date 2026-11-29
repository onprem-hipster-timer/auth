//go:build integration

package integration

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/onprem-hipster-timer/auth/internal/kratosconfig"
	"github.com/onprem-hipster-timer/auth/internal/layout"
)

// hydraKeys는 Hydra 관리 API의 API 토큰 서명 키 세트 주소다.
var hydraKeys = "http://127.0.0.1:" + strconv.Itoa(layout.HydraAdminPort) + "/admin/keys/" + kratosconfig.SigningKeySet

// tokenizeFailedJSON은 토큰 변환 요청에 Kratos가 status로 응답했을 때 policy 서비스가 바꾼 본문이다.
func tokenizeFailedJSON(status int) string {
	return `{"error":{"id":"tokenize_failed","code":` + strconv.Itoa(status) + `,"status":"` + http.StatusText(status) +
		`","reason":"API 토큰을 발급할 수 없습니다."}}`
}

// tokenize는 세션 토큰 session으로 Envoy에 /identity/sessions/whoami?tokenize_as=api를 요청한다.
func tokenize(t *testing.T, session string) reply {
	t.Helper()
	resp := send(t, "GET", "/identity/sessions/whoami?tokenize_as="+kratosconfig.APITokenTemplate, http.Header{"X-Session-Token": {session}}, "")
	if resp.err != nil {
		t.Fatal(resp.err)
	}
	return resp
}

// apiToken은 세션 토큰 session으로 받은 JWT다. 200이 아니거나 tokenized가 없으면 실패한다.
func apiToken(t *testing.T, session string) string {
	t.Helper()
	resp := tokenize(t, session)
	var body struct {
		Tokenized string `json:"tokenized"`
	}
	if resp.status != 200 || json.Unmarshal([]byte(resp.body), &body) != nil || body.Tokenized == "" {
		t.Fatalf("토큰 변환 응답: %d %s", resp.status, resp.body)
	}
	return body.Tokenized
}

// discovery는 Envoy로 받은 Hydra의 discovery 문서의 issuer와, 그 jwks_uri를 Envoy로 요청해 받은 키다.
func discovery(t *testing.T) (issuer string, keys []map[string]any) {
	t.Helper()
	resp := send(t, "GET", "/.well-known/openid-configuration", http.Header{}, "")
	var config struct {
		Issuer  string `json:"issuer"`
		JWKSURI string `json:"jwks_uri"`
	}
	if resp.err != nil || resp.status != 200 || json.Unmarshal([]byte(resp.body), &config) != nil || !strings.HasPrefix(config.JWKSURI, envoyURL+"/") {
		t.Fatalf("discovery 응답: %+v", resp)
	}
	jwks := send(t, "GET", strings.TrimPrefix(config.JWKSURI, envoyURL), http.Header{}, "")
	var set struct {
		Keys []map[string]any `json:"keys"`
	}
	if jwks.err != nil || jwks.status != 200 || json.Unmarshal([]byte(jwks.body), &set) != nil || len(set.Keys) == 0 {
		t.Fatalf("JWKS 응답: %+v", jwks)
	}
	return config.Issuer, set.Keys
}

// apiClaims는 API 토큰의 claims다. Email이 nil이면 email claim이 없다.
type apiClaims struct {
	Iss           string  `json:"iss"`
	Aud           string  `json:"aud"`
	Sub           string  `json:"sub"`
	SchemaID      string  `json:"schema_id"`
	Email         *string `json:"email"`
	EmailVerified bool    `json:"email_verified"`
	Name          string  `json:"name"`
	Iat           int64   `json:"iat"`
	Exp           int64   `json:"exp"`
}

func decodeSegment(s string, out any) error {
	data, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

// verifyJWT는 token의 ES256 서명을 keys 중 kid가 같은 P-256 키로 검증하고 kid와 claims를 반환한다.
func verifyJWT(token string, keys []map[string]any) (kid string, claims apiClaims, err error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", claims, errors.New("JWT 형식이 아님")
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := decodeSegment(parts[0], &header); err != nil {
		return "", claims, err
	}
	if header.Alg != "ES256" || header.Kid == "" {
		return "", claims, errors.New("헤더 " + parts[0])
	}
	var key map[string]any
	for _, k := range keys {
		if k["kid"] == header.Kid {
			key = k
		}
	}
	if key == nil || key["kty"] != "EC" || key["crv"] != "P-256" {
		return "", claims, errors.New("게시된 키에 kid " + header.Kid + "의 P-256 키가 없음")
	}
	x, errX := base64.RawURLEncoding.DecodeString(key["x"].(string))
	y, errY := base64.RawURLEncoding.DecodeString(key["y"].(string))
	if err := errors.Join(errX, errY); err != nil || len(x) != 32 || len(y) != 32 {
		return "", claims, errors.New("키 좌표를 읽을 수 없음")
	}
	public, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...))
	if err != nil {
		return "", claims, err
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(signature) != 64 {
		return "", claims, errors.New("서명 길이가 64바이트가 아님")
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	r, s := new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])
	if !ecdsa.Verify(public, digest[:], r, s) {
		return "", claims, errors.New("서명 검증 실패")
	}
	return header.Kid, claims, decodeSegment(parts[1], &claims)
}

// mustVerify는 verifyJWT가 실패하면 테스트를 실패시킨다.
func mustVerify(t *testing.T, token string, keys []map[string]any) (string, apiClaims) {
	t.Helper()
	kid, claims, err := verifyJWT(token, keys)
	if err != nil {
		t.Fatal(err)
	}
	return kid, claims
}

// signingKey는 Hydra 관리 API가 반환한 서명 키의 kid, alg, crv다(비밀 키 값은 읽지 않는다).
type signingKey struct {
	Kid string `json:"kid"`
	Alg string `json:"alg"`
	Crv string `json:"crv"`
}

// signingKeys는 Hydra 관리 API로 읽은 서명 키 세트의 키(Hydra가 반환한 순서)다.
func signingKeys(t *testing.T) []signingKey {
	t.Helper()
	var set struct {
		Keys []signingKey `json:"keys"`
	}
	getJSON(t, hydraKeys, &set)
	return set.Keys
}

// adminRequest는 Hydra·Kratos 관리 API에 method로 요청하고 상태 코드를 반환한다.
func adminRequest(t *testing.T, method, url, body string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// addSigningKey는 Hydra 관리 API로 서명 키 세트에 kid의 ES256 키를 추가한다.
func addSigningKey(t *testing.T, kid string) {
	t.Helper()
	if status := adminRequest(t, "POST", hydraKeys, `{"alg":"ES256","use":"sig","kid":"`+kid+`"}`); status != 201 {
		t.Fatalf("키 생성 응답 %d", status)
	}
}

// newVerifiedMember는 Kratos 관리 API로 인증한 주소의 회원 identity를 만들고 그 이메일을 반환한다.
func newVerifiedMember(t *testing.T) string {
	t.Helper()
	email := memberEmail()
	body, _ := json.Marshal(map[string]any{
		"schema_id":            "default",
		"traits":               map[string]any{"email": email},
		"credentials":          map[string]any{"password": map[string]any{"config": map[string]any{"password": password}}},
		"verifiable_addresses": []any{map[string]any{"value": email, "via": "email", "verified": true, "status": "completed"}},
	})
	if status := adminRequest(t, "POST", kratosAdmin+"/admin/identities", string(body)); status != 201 {
		t.Fatalf("회원 identity 생성 응답 %d", status)
	}
	return email
}

// whoamiIdentityID는 세션 토큰 session의 identity id다.
func whoamiIdentityID(t *testing.T, session string) string {
	t.Helper()
	resp := send(t, "GET", "/identity/sessions/whoami", http.Header{"X-Session-Token": {session}}, "")
	var body struct {
		Identity struct {
			ID string `json:"id"`
		} `json:"identity"`
	}
	if resp.status != 200 || json.Unmarshal([]byte(resp.body), &body) != nil || body.Identity.ID == "" {
		t.Fatalf("whoami 응답: %d %s", resp.status, resp.body)
	}
	return body.Identity.ID
}

// kids는 keys의 kid다.
func kids(keys []map[string]any) []string {
	var out []string
	for _, k := range keys {
		kid, _ := k["kid"].(string)
		out = append(out, kid)
	}
	return out
}

// privateKeyParams는 keys에 있는 비밀 키 값(RFC 7518)의 이름이다.
func privateKeyParams(keys []map[string]any) []string {
	var out []string
	for _, key := range keys {
		for _, name := range []string{"d", "p", "q", "dp", "dq", "qi", "oth", "k"} {
			if _, ok := key[name]; ok {
				out = append(out, name)
			}
		}
	}
	return out
}

// sendTo는 url에 헤더 없이 GET으로 요청하고 상태 코드를 반환한다.
func sendTo(t *testing.T, url string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// kratosError는 Kratos 오류 응답 본문의 error.code와 error.reason이다.
func kratosError(body string) (code int, reason string) {
	var e struct {
		Error struct {
			Code   int    `json:"code"`
			Reason string `json:"reason"`
		} `json:"error"`
	}
	_ = json.Unmarshal([]byte(body), &e)
	return e.Error.Code, e.Error.Reason
}
