package consent

import (
	"maps"

	"github.com/onprem-hipster-timer/auth/internal/consent/internal/identityclaims"
)

// ClaimNames는 인가 요청 수락이 액세스 토큰과 ID 토큰에 넣는 클레임 이름(identityclaims.Names)이다. cmd/policy config가 이 이름을
// Hydra 추가 설정(hydraconfig.Render)에 넘긴다.
var ClaimNames = identityclaims.Names

// idTokenClaims는 리프레시 토큰 갱신이 ID 토큰에 담을 클레임이다. claims에 갱신 전 ID 토큰의 sid(Hydra가 인가 때 넣는 로그인
// 세션 id)를 더한다. Hydra는 로그아웃 요청의 id_token_hint에서 sid로 로그인 세션을 찾는다. sid가 빈 값이 아닌 문자열이 아니면
// claims와 같은 값이다.
func idTokenClaims(claims map[string]any, sid any) map[string]any {
	out := maps.Clone(claims)
	if s, ok := sid.(string); ok && s != "" {
		out["sid"] = s
	}
	return out
}
