// Package identityclaims는 인가 요청 수락과 리프레시 토큰 갱신이 토큰에 넣는 Kratos identity의 클레임이다.
package identityclaims

import (
	"maps"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/ory/kratosapi"
)

// Names는 인가 요청 수락이 액세스 토큰과 ID 토큰에 넣는 클레임 이름이다. cmd/policy config가 이 이름을 Hydra 추가 설정
// (hydraconfig.Render)에 넘겨 oauth2.allowed_top_level_claims가 같은 이름을 같은 순서로 허용한다.
var Names = []string{"schema_id", "email", "email_verified", "name"}

// Of는 identity의 클레임이다.
//
//   - schema_id: identity의 schema id
//   - email: traits.email. traits에 email이 없거나 null이면 넣지 않는다
//   - email_verified: 인증을 마친 이메일 주소(via email) 중 값이 traits.email과 같은(ASCII 대소문자 구분 없이) 주소가 있으면 true
//   - name: traits.name. traits에 name이 없으면 넣지 않는다
func Of(identity *kratosapi.Identity) map[string]any {
	claims := map[string]any{"schema_id": identity.SchemaId, "email_verified": false}
	traits, _ := identity.Traits.(map[string]any)
	email, hasEmail := traits["email"]
	if hasEmail && email != nil {
		claims["email"] = email
	}
	if name, ok := traits["name"]; ok {
		claims["name"] = name
	}
	address, isString := email.(string)
	for _, a := range value(identity.VerifiableAddresses) {
		if isString && a.Via == kratosapi.Email && a.Verified && asciiLower(a.Value) == asciiLower(address) {
			claims["email_verified"] = true
		}
	}
	return claims
}

// WithSID는 리프레시 토큰 갱신이 ID 토큰에 담을 클레임이다. claims에 갱신 전 ID 토큰의 sid(Hydra가 인가 때 넣는 로그인
// 세션 id)를 더한다. Hydra는 로그아웃 요청의 id_token_hint에서 sid로 로그인 세션을 찾는다. sid가 빈 값이 아닌 문자열이 아니면
// claims와 같은 값이다.
func WithSID(claims map[string]any, sid any) map[string]any {
	out := maps.Clone(claims)
	if s, ok := sid.(string); ok && s != "" {
		out["sid"] = s
	}
	return out
}

// asciiLower는 s의 ASCII 대문자만 소문자로 바꾼 값이다.
func asciiLower(s string) string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, s)
}

// value는 p가 가리키는 값이다. p가 nil이면 빈 값이다.
func value[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
