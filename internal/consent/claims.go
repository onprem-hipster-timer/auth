package consent

import "strings"

// ClaimNames는 승인 요청 수락이 액세스 토큰과 ID 토큰에 넣는 클레임 이름이다. deploy/hydra/hydra.yml의
// oauth2.allowed_top_level_claims가 같은 이름을 같은 순서로 허용한다.
var ClaimNames = []string{"schema_id", "email", "email_verified", "name"}

// Identity는 Kratos 관리 API가 반환하는 identity 중 클레임을 만들고 리프레시 토큰 갱신을 허용할지 정하는 데 쓰는 값이다.
type Identity struct {
	SchemaID string `json:"schema_id"`
	// State는 identity의 상태(active, inactive)다. 클레임에는 넣지 않는다
	State               string         `json:"state"`
	Traits              map[string]any `json:"traits"`
	VerifiableAddresses []struct {
		Value    string `json:"value"`
		Via      string `json:"via"`
		Verified bool   `json:"verified"`
	} `json:"verifiable_addresses"`
}

// Claims는 identity의 클레임이다.
//
//   - schema_id: identity의 schema id
//   - email: traits.email. traits에 email이 없거나 null이면 넣지 않는다
//   - email_verified: 인증을 마친 이메일 주소(via email) 중 값이 traits.email과 같은(ASCII 대소문자 구분 없이) 주소가 있으면 true
//   - name: traits.name. traits에 name이 없으면 넣지 않는다
func Claims(identity Identity) map[string]any {
	claims := map[string]any{"schema_id": identity.SchemaID, "email_verified": false}
	email, hasEmail := identity.Traits["email"]
	if hasEmail && email != nil {
		claims["email"] = email
	}
	if name, ok := identity.Traits["name"]; ok {
		claims["name"] = name
	}
	address, isString := email.(string)
	for _, a := range identity.VerifiableAddresses {
		if isString && a.Via == "email" && a.Verified && asciiLower(a.Value) == asciiLower(address) {
			claims["email_verified"] = true
		}
	}
	return claims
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
