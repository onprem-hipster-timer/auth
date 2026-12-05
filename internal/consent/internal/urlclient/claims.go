package urlclient

import "github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"

// TokenClaims는 req를 수락할 때 토큰에 넣는 클레임이다. Is인 req이면 claims 중 리소스 서버가 쓰는 schema_id만 남기고(계정의
// 이메일 주소와 이름을 넣지 않는다), 아니면 claims 그대로다.
func TokenClaims(req *hydraapi.OAuth2ConsentRequest, claims map[string]any) map[string]any {
	if !Is(req) {
		return claims
	}
	return minimal(claims)
}

// RefreshedClaims는 리프레시 토큰 갱신이 토큰에 넣는 클레임이다. 인가 때 액세스 토큰에 넣은 클레임 issued(Hydra 세션의
// extra)가 TokenClaims가 schema_id만 남긴 것이면 claims도 schema_id만 남긴다. 인가 서비스가 넣는 다른 클레임에는 email_verified가
// 언제나 있다.
func RefreshedClaims(issued, claims map[string]any) map[string]any {
	if _, full := issued["email_verified"]; issued == nil || full {
		return claims
	}
	return minimal(claims)
}

func minimal(claims map[string]any) map[string]any {
	return map[string]any{"schema_id": claims["schema_id"]}
}
