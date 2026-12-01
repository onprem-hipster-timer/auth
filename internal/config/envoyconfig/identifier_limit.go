package envoyconfig

import (
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	ratelimitv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/common/ratelimit/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// identifierLimitFilter는 policy 서비스가 붙인 식별자 키마다 요청을 세는 local_ratelimit 필터의 이름이다.
const identifierLimitFilter = "identifier_limit"

// IdentifierLimitRequests는 Envoy가 식별자별로 세는 요청이다. 문서의 요청 제한 표가 쓴다.
const IdentifierLimitRequests = "policy 서비스의 검사를 모두 통과한 로그인, 회원 가입, 이메일 인증, 계정 복구의 POST·PUT·PATCH·DELETE " +
	"요청 중 식별자가 있는 요청. policy 서비스가 메서드, 제출 경로, 식별자(앞뒤 공백을 제거하고 소문자로 바꾼 값)의 해시를 키로 " +
	"넘기고, Envoy가 키마다 센다. 클라이언트 주소와 상관없이 같은 키는 함께 센다. policy 서비스가 거부한 요청은 세지 않는다"

// identifierLimit은 policy 서비스가 동적 메타데이터(layout.IdentifierLimitNamespace)로 넘긴 키마다 요청을 세는 필터다. 키마다
// rl.Window마다 rl.PerIdentifier개씩 고르게 채워지는 토큰을 rl.PerIdentifier개까지 모아 둔다. 키가 없는 요청은 세지 않는다.
func identifierLimit(rl *RateLimit) *hcmv3.HttpFilter {
	return localRateLimit(identifierLimitFilter, layout.IdentifierLimitKeys,
		[]*ratelimitv3.LocalRateLimitDescriptor{{
			Entries:     []*ratelimitv3.RateLimitDescriptor_Entry{{Key: identifierLimitFilter}},
			TokenBucket: tokenBucket(rl.PerIdentifier, rl.Window),
		}},
		metadataAction(routev3.RateLimit_Action_MetaData_DYNAMIC,
			layout.IdentifierLimitNamespace, layout.IdentifierLimitKey, identifierLimitFilter),
	)
}
