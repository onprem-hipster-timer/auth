package envoyconfig

import (
	"strings"

	accesslogv3 "github.com/envoyproxy/go-control-plane/envoy/config/accesslog/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	celv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/access_loggers/filters/cel/v3"
	ratelimitv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/common/ratelimit/v3"
	localratelimitv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/local_ratelimit/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	metadatav3 "github.com/envoyproxy/go-control-plane/envoy/type/metadata/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

const (
	// addressLimitFilter는 클라이언트 주소마다 요청을 세는 local_ratelimit 필터의 이름이다.
	addressLimitFilter = "address_limit"
	// limitMetadata는 요청 제한이 세는 경로에 붙이는 경로 메타데이터의 이름공간과 키다. 값은 제한의 이름이다.
	limitMetadata = "auth"
	limitKey      = "limit"
)

// AddressLimitRequests는 Envoy가 클라이언트 주소마다 세는 요청이다. 문서의 요청 제한 표가 쓴다.
const AddressLimitRequests = "`" + layout.IdentityPrefix + "` 하위 요청 중 셀프서비스 제출 경로(대소문자 구분 없음, 끝 슬래시 허용)의 " +
	"GET 요청과 모든 경로의 POST·PUT·PATCH·DELETE 요청(설정 변경 포함), ASCII 밖의 문자가 있는 경로의 GET 요청. 관리 경로는 세지 않는다. policy 서비스에 묻기 전에 센다"

// addressLimitMethods는 클라이언트 주소마다 따로 세는 메서드다. 경로 표시(limitedRoute)가 있는 경로에서 이 밖의 메서드는 세지 않는다.
var addressLimitMethods = []string{"GET", "POST", "PUT", "PATCH", "DELETE"}

// limitedRoute는 r에 클라이언트 주소마다 세는 요청 제한의 표시(경로 메타데이터)를 붙인다.
func limitedRoute(r *routev3.Route) *routev3.Route {
	r.Metadata = &corev3.Metadata{FilterMetadata: map[string]*structpb.Struct{
		limitMetadata: {Fields: map[string]*structpb.Value{limitKey: structpb.NewStringValue(addressLimitFilter)}},
	}}
	return r
}

// addressLimit는 표시(limitedRoute)가 있는 경로의 요청을 메서드(addressLimitMethods)와 클라이언트 주소마다 세는 필터다. 각 주소는
// rl.Window마다 rl.PerAddress개씩 고르게 채워지는 토큰을 rl.PerAddress개까지 모아 두고, 요청마다 하나를 쓴다. 토큰이 없으면 429와
// 다음 토큰까지 남은 초(Retry-After)로 답한다. 표시가 없는 경로의 요청은 세지 않는다.
func addressLimit(rl *RateLimit) *hcmv3.HttpFilter {
	tokens := uint32(rl.PerAddress) //nolint:gosec // FromEnv가 maxRateLimitValue(uint32 범위) 이하만 받는다
	bucket := &typev3.TokenBucket{
		MaxTokens:     tokens,
		TokensPerFill: wrapperspb.UInt32(tokens),
		FillInterval:  durationpb.New(rl.Window),
	}
	var descriptors []*ratelimitv3.LocalRateLimitDescriptor
	for _, method := range addressLimitMethods {
		descriptors = append(descriptors, &ratelimitv3.LocalRateLimitDescriptor{
			Entries: []*ratelimitv3.RateLimitDescriptor_Entry{
				{Key: limitKey, Value: addressLimitFilter}, {Key: "method", Value: method}, {Key: "remote_address"},
			},
			TokenBucket: bucket,
		})
	}
	all := &corev3.RuntimeFractionalPercent{DefaultValue: &typev3.FractionalPercent{Numerator: 100}}
	return &hcmv3.HttpFilter{Name: addressLimitFilter, ConfigType: typed(&localratelimitv3.LocalRateLimit{
		StatPrefix:             addressLimitFilter,
		FilterEnabled:          all,
		FilterEnforced:         all,
		EnableRetryAfterHeader: true,
		MaxDynamicDescriptors:  wrapperspb.UInt32(layout.AddressLimitAddresses),
		Descriptors:            descriptors,
		RateLimits: []*routev3.RateLimit{{Actions: []*routev3.RateLimit_Action{
			{ActionSpecifier: &routev3.RateLimit_Action_Metadata{Metadata: &routev3.RateLimit_Action_MetaData{
				DescriptorKey: limitKey,
				MetadataKey: &metadatav3.MetadataKey{
					Key: limitMetadata, Path: []*metadatav3.MetadataKey_PathSegment{{
						Segment: &metadatav3.MetadataKey_PathSegment_Key{Key: limitKey},
					}},
				},
				Source: routev3.RateLimit_Action_MetaData_ROUTE_ENTRY,
			}}},
			{ActionSpecifier: &routev3.RateLimit_Action_RequestHeaders_{RequestHeaders: &routev3.RateLimit_Action_RequestHeaders{
				HeaderName: ":method", DescriptorKey: "method",
			}}},
			{ActionSpecifier: &routev3.RateLimit_Action_RemoteAddress_{
				RemoteAddress: &routev3.RateLimit_Action_RemoteAddress{},
			}},
		}}},
	})}
}

// rateLimitedDetails는 local_ratelimit 필터가 거절한 응답의 응답 코드 상세(%RESPONSE_CODE_DETAILS%)다.
const rateLimitedDetails = "local_rate_limited"

// rateLimitedReply는 요청 제한 필터가 거절한 응답(rateLimitedDetails)의 본문을 apierror.RateLimited로 바꾼다. retry_after는
// 필터가 붙인 Retry-After 값이다. 다른 로컬 응답은 바꾸지 않는다.
func rateLimitedReply() *hcmv3.LocalReplyConfig {
	body := strings.ReplaceAll(apierror.RateLimited.Template().Body, "%", "%%")
	body = strings.Replace(body, "%%d", "%RESP(RETRY-AFTER)%", 1)
	return &hcmv3.LocalReplyConfig{Mappers: []*hcmv3.ResponseMapper{{
		Filter: &accesslogv3.AccessLogFilter{FilterSpecifier: &accesslogv3.AccessLogFilter_ExtensionFilter{
			ExtensionFilter: &accesslogv3.ExtensionFilter{
				Name: "envoy.access_loggers.extension_filters.cel",
				ConfigType: &accesslogv3.ExtensionFilter_TypedConfig{TypedConfig: mustAny(&celv3.ExpressionFilter{
					Expression: "response.code_details == '" + rateLimitedDetails + "'",
				})},
			},
		}},
		BodyFormatOverride: &corev3.SubstitutionFormatString{
			Format: &corev3.SubstitutionFormatString_TextFormatSource{TextFormatSource: &corev3.DataSource{
				Specifier: &corev3.DataSource_InlineString{InlineString: body},
			}},
			ContentType: "application/json",
		},
	}}}
}
