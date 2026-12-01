package envoyconfig

import (
	"strings"
	"time"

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
	// methodKey는 클라이언트 주소마다 세는 키에서 메서드 항목의 이름이다.
	methodKey = "method"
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
	bucket := tokenBucket(rl.PerAddress, rl.Window)
	var descriptors []*ratelimitv3.LocalRateLimitDescriptor
	for _, method := range addressLimitMethods {
		descriptors = append(descriptors, &ratelimitv3.LocalRateLimitDescriptor{
			Entries: []*ratelimitv3.RateLimitDescriptor_Entry{
				{Key: limitKey, Value: addressLimitFilter}, {Key: methodKey, Value: method}, {Key: "remote_address"},
			},
			TokenBucket: bucket,
		})
	}
	return localRateLimit(addressLimitFilter, layout.AddressLimitAddresses, descriptors,
		metadataAction(routev3.RateLimit_Action_MetaData_ROUTE_ENTRY, limitMetadata, limitKey, limitKey),
		&routev3.RateLimit_Action{ActionSpecifier: &routev3.RateLimit_Action_RequestHeaders_{
			RequestHeaders: &routev3.RateLimit_Action_RequestHeaders{HeaderName: ":method", DescriptorKey: methodKey},
		}},
		&routev3.RateLimit_Action{ActionSpecifier: &routev3.RateLimit_Action_RemoteAddress_{
			RemoteAddress: &routev3.RateLimit_Action_RemoteAddress{},
		}},
	)
}

// tokenBucket은 window마다 limit개씩 고르게 채워지는 토큰을 limit개까지 모아 두는 버킷이다.
func tokenBucket(limit int, window time.Duration) *typev3.TokenBucket {
	tokens := uint32(limit) //nolint:gosec // FromEnv가 maxRateLimitValue(uint32 범위) 이하만 받는다
	return &typev3.TokenBucket{
		MaxTokens: tokens, TokensPerFill: wrapperspb.UInt32(tokens), FillInterval: durationpb.New(window),
	}
}

// localRateLimit은 actions로 만든 키가 descriptors 중 하나와 맞는 요청만 세는 local_ratelimit 필터다. 값을 비운 항목은 값마다
// 따로 세고, 그 값을 maxKeys개까지 기억한다. 맞는 것이 없는 요청은 세지 않는다. 거절하면 429와 Retry-After로 답하고
// x-ratelimit-* 헤더는 붙이지 않는다.
func localRateLimit(
	name string, maxKeys uint32, descriptors []*ratelimitv3.LocalRateLimitDescriptor, actions ...*routev3.RateLimit_Action,
) *hcmv3.HttpFilter {
	all := &corev3.RuntimeFractionalPercent{DefaultValue: &typev3.FractionalPercent{Numerator: 100}}
	return &hcmv3.HttpFilter{Name: name, ConfigType: typed(&localratelimitv3.LocalRateLimit{
		StatPrefix:             name,
		FilterEnabled:          all,
		FilterEnforced:         all,
		EnableRetryAfterHeader: true,
		MaxDynamicDescriptors:  wrapperspb.UInt32(maxKeys),
		Descriptors:            descriptors,
		RateLimits:             []*routev3.RateLimit{{Actions: actions}},
	})}
}

// metadataAction은 source 메타데이터의 namespace.key 값을 descriptorKey 항목으로 넣는 동작이다. 값이 없으면 키를 만들지 않아
// 세지 않는다.
func metadataAction(
	source routev3.RateLimit_Action_MetaData_Source, namespace, key, descriptorKey string,
) *routev3.RateLimit_Action {
	metadata := &routev3.RateLimit_Action_MetaData{
		DescriptorKey: descriptorKey,
		MetadataKey: &metadatav3.MetadataKey{Key: namespace, Path: []*metadatav3.MetadataKey_PathSegment{{
			Segment: &metadatav3.MetadataKey_PathSegment_Key{Key: key},
		}}},
		Source: source,
	}
	return &routev3.RateLimit_Action{ActionSpecifier: &routev3.RateLimit_Action_Metadata{Metadata: metadata}}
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
