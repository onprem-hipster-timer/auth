package hydranames

import "slices"

// OfflineAccess는 리프레시 토큰을 요청하는 scope의 표준 이름이다(OpenID Connect Core 11절).
const OfflineAccess = "offline_access"

// Offline은 리프레시 토큰을 요청하는 scope의 Hydra 전용 이름이다. Hydra는 OfflineAccess와 똑같이 다룬다.
const Offline = "offline"

// RefreshScopes는 리프레시 토큰을 요청하는 scope다. Hydra는 허용한 scope에 이 중 하나가 있을 때만 리프레시 토큰을 발급한다.
var RefreshScopes = []string{OfflineAccess, Offline}

// StandardScopes는 scopes의 Offline을 OfflineAccess로 바꾼 목록이다. 순서는 그대로이고, 바꾼 뒤 같은 이름이 여러 번 있으면 처음 것만
// 남긴다. 언제나 새 목록을 반환하며 scopes가 비어 있으면 nil이 아닌 빈 목록이다.
func StandardScopes(scopes []string) []string {
	out := []string{}
	for _, scope := range scopes {
		if scope == Offline {
			scope = OfflineAccess
		}
		if !slices.Contains(out, scope) {
			out = append(out, scope)
		}
	}
	return out
}
