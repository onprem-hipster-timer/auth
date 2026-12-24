package consent

import "github.com/onprem-hipster-timer/auth/internal/consent/internal/identityclaims"

// ClaimNames는 인가 요청 수락이 액세스 토큰과 ID 토큰에 넣는 클레임 이름(identityclaims.Names)이다. cmd/policy config가 이 이름을
// Hydra 추가 설정(hydraconfig.Render)에 넘긴다.
var ClaimNames = identityclaims.Names
