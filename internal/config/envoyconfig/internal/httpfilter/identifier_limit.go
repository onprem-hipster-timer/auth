package httpfilter

import (
	"time"

	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	ratelimitv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/common/ratelimit/v3"
	localratelimitv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/local_ratelimit/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// IdentifierLimitName은 policy 서비스가 붙인 식별자 키마다 요청을 세는 local_ratelimit 필터의 이름이다.
const IdentifierLimitName = "identifier_limit"

// IdentifierLimitRequests는 Envoy가 식별자별로 세는 요청이다. 문서의 요청 제한 표가 쓴다.
const IdentifierLimitRequests = "policy 서비스의 검사를 모두 통과한 로그인, 회원 가입, 이메일 인증, 계정 복구의 POST·PUT·PATCH·DELETE " +
	"요청 중 식별자가 있는 요청. policy 서비스가 메서드, 제출 경로, 식별자(앞뒤 공백을 제거하고 소문자로 바꾼 값)의 해시를 키로 " +
	"넘기고, Envoy가 키마다 센다. 클라이언트 주소와 상관없이 같은 키는 함께 센다. policy 서비스가 거부한 요청은 세지 않는다"

// IdentifierLimit은 policy 서비스가 동적 메타데이터(layout.IdentifierLimitNamespace)로 넘긴 키마다 요청을 세는 필터다. 키마다
// window마다 limit개씩 고르게 채워지는 토큰을 limit개까지 모아 둔다. 키가 없는 요청은 세지 않는다.
func IdentifierLimit(limit int, window time.Duration) *hcmv3.HttpFilter {
	return localRateLimit(IdentifierLimitName, &localratelimitv3.LocalRateLimit{
		MaxDynamicDescriptors: wrapperspb.UInt32(layout.IdentifierLimitKeys),
		Descriptors: []*ratelimitv3.LocalRateLimitDescriptor{{
			Entries:     []*ratelimitv3.RateLimitDescriptor_Entry{{Key: IdentifierLimitName}},
			TokenBucket: tokenBucket(limit, window),
		}},
		RateLimits: []*routev3.RateLimit{{Actions: []*routev3.RateLimit_Action{
			metadataAction(routev3.RateLimit_Action_MetaData_DYNAMIC,
				layout.IdentifierLimitNamespace, layout.IdentifierLimitKey, IdentifierLimitName),
		}}},
	})
}
