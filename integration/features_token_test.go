//go:build integration

package integration

import (
	"encoding/base64"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/kratosconfig"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// rotatedKeyPrefix는 키 교체 테스트가 추가하는 키의 kid 접두사다. Kratos를 다시 시작한 뒤의 테스트
// (TestEnvoyWithFeaturesRestartedKratosAPIToken)가 이 키로 서명하는지 확인한다.
const rotatedKeyPrefix = "rotated-"

// tokenTTL은 features.env의 API_TOKEN_TTL이다.
func tokenTTL(t *testing.T) int64 {
	t.Helper()
	d, err := time.ParseDuration(policy.APITokenTTLEnv.Value())
	if err != nil {
		t.Fatal(err)
	}
	return int64(d / time.Second)
}

// 이 테스트는 Kratos가 서명 키를 아직 읽지 않은 상태에서 시작해야 한다(키 세트가 없을 때의 응답을 확인한다).
// compose.features.yaml의 test-features-ory는 hydra-keys를 두 번 실행한 뒤 시작한다.
func TestEnvoyWithFeaturesKratosAPIToken(t *testing.T) {
	startKratosPolicy(t)
	startHooks(t)
	email := newMember(t, password)
	session := loginToken(t, email)
	audience := policy.APITokenAudienceEnv.Value()

	t.Run("hydra-keys를 두 번 실행해도 서명 키 세트에는 ES256 키가 하나다", func(t *testing.T) {
		keys := signingKeys(t)
		if len(keys) != 1 || keys[0].Alg != "ES256" || keys[0].Crv != "P-256" {
			t.Fatalf("키 %d개: %v", len(keys), keys)
		}
	})

	t.Run("서명 키 세트가 없으면 토큰 변환 요청에 500 tokenize_failed로 응답하고, 키를 추가하면 Kratos를 다시 시작하지 않아도 JWT를 반환한다", func(t *testing.T) {
		if status := adminRequest(t, "DELETE", hydraKeys, ""); status != 204 {
			t.Fatalf("키 세트 삭제 응답 %d", status)
		}
		resp := tokenize(t, session)
		addSigningKey(t, "")
		if resp.status != 500 || resp.body != tokenizeFailedJSON(500) || resp.header.Get("Content-Type") != "application/json" {
			t.Fatalf("토큰 변환 응답: %d %s", resp.status, resp.body)
		}
		apiToken(t, session)
	})

	issuer, keys := discovery(t)
	t.Run("인증한 회원의 세션으로 받은 JWT는 discovery 문서의 jwks_uri로 받은 ES256 키로 검증되고 claims는 설정한 값이다", func(t *testing.T) {
		token := apiToken(t, session)
		_, claims := mustVerify(t, token, keys)
		if claims.Iss != issuer || claims.Aud != audience || claims.Sub != whoamiIdentityID(t, session) || claims.SchemaID != "default" ||
			claims.Email == nil || *claims.Email != email || !claims.EmailVerified || claims.Exp-claims.Iat != tokenTTL(t) {
			t.Fatalf("claims %+v, issuer %q", claims, issuer)
		}
		if audience != `app-api"'\x` {
			t.Fatalf("features.env의 API_TOKEN_AUDIENCE %q", audience)
		}
	})

	t.Run("서명이나 claims를 바꾼 JWT는 검증되지 않는다", func(t *testing.T) {
		for _, changed := range tampered(t, apiToken(t, session), apiToken(t, loginToken(t, email))) {
			if _, _, err := verifyJWT(changed, keys); err == nil {
				t.Fatalf("검증됨: %s", changed)
			}
		}
	})

	t.Run("게스트 세션으로 받은 JWT는 게스트 schema_id를 담고 email이 없다", func(t *testing.T) {
		handle := uniqueHandle("token")
		guestID := newGuestIdentity(t, handle, "민수")
		_, claims := mustVerify(t, apiToken(t, guestLogin(t, handle)), keys)
		if claims.SchemaID != policy.GuestSchemaIDEnv.Value() || claims.Email != nil || claims.EmailVerified || claims.Sub != guestID ||
			claims.Name != "민수" || claims.Aud != audience || claims.Iss != issuer {
			t.Fatalf("claims %+v", claims)
		}
	})
}

// TestEnvoyWithFeaturesKratosAPIToken 뒤에 실행한다. 키를 추가하므로 이 실행에서 API 토큰을 확인하는 마지막 테스트다.
func TestEnvoyWithFeaturesKratosAPITokenKeys(t *testing.T) {
	startKratosPolicy(t)
	session := loginToken(t, newVerifiedMember(t))
	_, keys := discovery(t)
	current, _ := mustVerify(t, apiToken(t, session), keys)

	t.Run("template 설정 값의 경로를 tokenize_as로 지정하면 Kratos의 500 응답 본문 대신 500 tokenize_failed로 응답한다", func(t *testing.T) {
		resp := send(t, "GET", "/identity/sessions/whoami?tokenize_as="+kratosconfig.APITokenTemplate+".jwks_url",
			http.Header{"X-Session-Token": {session}}, "")
		if resp.status != 500 || resp.body != tokenizeFailedJSON(500) {
			t.Fatalf("토큰 변환 응답: %d %s", resp.status, resp.body)
		}
	})

	t.Run("게시된 JWKS에는 비밀 키 값이 없다", func(t *testing.T) {
		if names := privateKeyParams(keys); len(names) != 0 {
			t.Fatalf("비밀 키 값 %q", names)
		}
	})

	t.Run("Hydra의 키 관리 경로는 공개 리스너와 관리 리스너에서 404다", func(t *testing.T) {
		path := "/admin/keys/" + kratosconfig.SigningKeySet
		for _, p := range []string{path, "/identity" + path} {
			public := send(t, "GET", p, http.Header{}, "")
			admin := sendTo(t, adminURL+p)
			if public.status != 404 || admin != 404 {
				t.Fatalf("%s: 공개 리스너 %d, 관리 리스너 %d", p, public.status, admin)
			}
		}
	})

	t.Run("키를 추가하면 Hydra는 두 키를 바로 게시하고, Kratos는 이전 키로 계속 서명하며 그 JWT는 게시된 키로 검증된다", func(t *testing.T) {
		rotated := rotatedKeyPrefix + strconv.FormatInt(time.Now().UnixNano(), 36)
		addSigningKey(t, rotated)
		set := signingKeys(t)
		_, published := discovery(t)
		if len(set) != 2 || set[0].Kid != rotated || set[1].Kid != current ||
			!slices.Contains(kids(published), rotated) || !slices.Contains(kids(published), current) {
			t.Fatalf("관리 API의 키 %v, 게시된 키 %q", set, kids(published))
		}
		if kid, _ := mustVerify(t, apiToken(t, session), published); kid != current {
			t.Fatalf("서명한 키 %s", kid)
		}
	})
}

// tampered는 token의 서명 한 비트를 바꾼 JWT와, token의 서명에 other의 claims를 붙인 JWT다.
func tampered(t *testing.T, token, other string) []string {
	t.Helper()
	parts := strings.Split(token, ".")
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(strings.Split(other, ".")) != 3 {
		t.Fatalf("JWT %s, %s", token, other)
	}
	signature[10] ^= 1
	return []string{
		parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(signature),
		parts[0] + "." + strings.Split(other, ".")[1] + "." + parts[2],
	}
}
