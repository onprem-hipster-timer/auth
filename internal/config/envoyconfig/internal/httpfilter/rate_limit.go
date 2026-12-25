package httpfilter

import (
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	ratelimitv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/common/ratelimit/v3"
	localratelimitv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/local_ratelimit/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	metadatav3 "github.com/envoyproxy/go-control-plane/envoy/type/metadata/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

const (
	// AddressLimitName은 클라이언트 주소마다 요청을 세는 local_ratelimit 필터의 이름이다.
	AddressLimitName = "address_limit"
	// limitMetadata는 요청 제한이 세는 경로에 붙이는 경로 메타데이터의 이름공간과 키다. 값은 제한의 이름이다.
	limitMetadata = "auth"
	limitKey      = "limit"
)

// AddressLimitRequests는 Envoy가 클라이언트 주소마다 세는 요청이다. 문서의 요청 제한 표가 쓴다.
const AddressLimitRequests = "`" + layout.IdentityPrefix + "` 하위 요청 중 셀프서비스 제출 경로(대소문자 구분 없음, 끝 슬래시 허용)의 " +
	"모든 요청, 다른 경로의 POST·PUT·PATCH·DELETE 요청, ASCII 밖의 문자가 있는 경로의 모든 요청. " +
	"`CLIENT_ID_METADATA_ENABLED`를 켜면 인가 엔드포인트(`" + layout.HydraAuthPath + "`, 끝 슬래시 하나 허용)의 모든 요청도 센다. " +
	"관리 경로는 세지 않는다. 메서드와 상관없이 같은 주소의 요청은 함께 센다. policy 서비스에 묻기 전에 센다"

// AddressLimitRoute는 클라이언트 주소마다 세는 경로에 붙이는 표시(경로 메타데이터)다.
func AddressLimitRoute() *corev3.Metadata {
	return &corev3.Metadata{FilterMetadata: map[string]*structpb.Struct{
		limitMetadata: {Fields: map[string]*structpb.Value{limitKey: structpb.NewStringValue(AddressLimitName)}},
	}}
}

// AddressLimit는 표시(AddressLimitRoute)가 있는 경로의 요청을 메서드와 상관없이 클라이언트 주소마다 세는 필터다. 각 주소는
// window마다 limit개씩 고르게 채워지는 토큰을 limit개까지 모아 두고, 요청마다 하나를 쓴다. 토큰이 없으면 429와
// 다음 토큰까지 남은 초(Retry-After)로 답한다. 표시가 없는 경로의 요청은 세지 않는다.
func AddressLimit(limit int, window time.Duration) *hcmv3.HttpFilter {
	return localRateLimit(AddressLimitName, layout.AddressLimitAddresses,
		[]*ratelimitv3.LocalRateLimitDescriptor{{
			Entries: []*ratelimitv3.RateLimitDescriptor_Entry{
				{Key: limitKey, Value: AddressLimitName}, {Key: "remote_address"},
			},
			TokenBucket: tokenBucket(limit, window),
		}},
		metadataAction(routev3.RateLimit_Action_MetaData_ROUTE_ENTRY, limitMetadata, limitKey, limitKey),
		&routev3.RateLimit_Action{ActionSpecifier: &routev3.RateLimit_Action_RemoteAddress_{
			RemoteAddress: &routev3.RateLimit_Action_RemoteAddress{},
		}},
	)
}

// tokenBucket은 window마다 limit개씩 고르게 채워지는 토큰을 limit개까지 모아 두는 버킷이다.
func tokenBucket(limit int, window time.Duration) *typev3.TokenBucket {
	tokens := uint32(limit) //nolint:gosec // envoyconfig.FromEnv가 uint32 범위 안의 값만 받는다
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
	return typedconfig.Filter(name, newLocalRateLimit(name, maxKeys, descriptors, actions...))
}

// newLocalRateLimit는 localRateLimit 필터의 설정이다.
func newLocalRateLimit(
	name string, maxKeys uint32, descriptors []*ratelimitv3.LocalRateLimitDescriptor, actions ...*routev3.RateLimit_Action,
) *localratelimitv3.LocalRateLimit {
	all := &corev3.RuntimeFractionalPercent{DefaultValue: &typev3.FractionalPercent{Numerator: 100}}
	return &localratelimitv3.LocalRateLimit{
		StatPrefix:             name,
		FilterEnabled:          all,
		FilterEnforced:         all,
		EnableRetryAfterHeader: true,
		MaxDynamicDescriptors:  wrapperspb.UInt32(maxKeys),
		Descriptors:            descriptors,
		RateLimits:             []*routev3.RateLimit{{Actions: actions}},
	}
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
