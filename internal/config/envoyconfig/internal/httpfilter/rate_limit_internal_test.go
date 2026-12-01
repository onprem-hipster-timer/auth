package httpfilter

import (
	"strings"
	"testing"
	"time"

	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	celv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/access_loggers/filters/cel/v3"
	localratelimitv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/local_ratelimit/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func localRateLimitConfig(t *testing.T, f *hcmv3.HttpFilter) *localratelimitv3.LocalRateLimit {
	t.Helper()
	var c localratelimitv3.LocalRateLimit
	require.NoError(t, f.GetTypedConfig().UnmarshalTo(&c))
	require.Equal(t, f.GetName(), c.GetStatPrefix())
	require.Equal(t, uint32(100), c.GetFilterEnabled().GetDefaultValue().GetNumerator())
	require.Equal(t, uint32(100), c.GetFilterEnforced().GetDefaultValue().GetNumerator())
	require.True(t, c.GetEnableRetryAfterHeader())
	require.Zero(t, c.GetEnableXRatelimitHeaders())
	require.Nil(t, c.GetTokenBucket(), "키가 맞지 않는 요청은 세지 않는다")
	return &c
}

func TestAddressLimit(t *testing.T) {
	f := AddressLimit(7, 30*time.Second)
	t.Run("주소와 메서드마다 limit개를 모아 두고 window마다 limit개를 채우며 Retry-After만 붙인다", func(t *testing.T) {
		require.Equal(t, AddressLimitName, f.GetName())
		c := localRateLimitConfig(t, f)
		require.Equal(t, uint32(layout.AddressLimitAddresses), c.GetMaxDynamicDescriptors().GetValue())
		var methods []string
		for _, d := range c.GetDescriptors() {
			entries := d.GetEntries()
			require.Len(t, entries, 3)
			require.Equal(t, limitKey, entries[0].GetKey())
			require.Equal(t, AddressLimitName, entries[0].GetValue())
			require.Equal(t, "method", entries[1].GetKey())
			require.Equal(t, "remote_address", entries[2].GetKey())
			require.Empty(t, entries[2].GetValue(), "주소마다 따로 센다")
			methods = append(methods, entries[1].GetValue())
			require.Equal(t, uint32(7), d.GetTokenBucket().GetMaxTokens())
			require.Equal(t, uint32(7), d.GetTokenBucket().GetTokensPerFill().GetValue())
			require.Equal(t, 30*time.Second, d.GetTokenBucket().GetFillInterval().AsDuration())
		}
		require.ElementsMatch(t, []string{"GET", "POST", "PUT", "PATCH", "DELETE"}, methods)
	})
	t.Run("경로 표시(AddressLimitRoute)가 있는 경로의 요청만 메서드와 주소로 센다", func(t *testing.T) {
		actions := localRateLimitConfig(t, f).GetRateLimits()[0].GetActions()
		require.Len(t, actions, 3)
		m := actions[0].GetMetadata()
		require.Equal(t, routev3.RateLimit_Action_MetaData_ROUTE_ENTRY, m.GetSource())
		require.False(t, m.GetSkipIfAbsent(), "표시가 없는 경로는 세지 않는다")
		mark := AddressLimitRoute().GetFilterMetadata()[m.GetMetadataKey().GetKey()]
		require.Equal(t, AddressLimitName, mark.GetFields()[m.GetMetadataKey().GetPath()[0].GetKey()].GetStringValue())
		require.Equal(t, ":method", actions[1].GetRequestHeaders().GetHeaderName())
		require.NotNil(t, actions[2].GetRemoteAddress())
	})
}

func TestIdentifierLimit(t *testing.T) {
	t.Run("키마다 limit개를 모아 두고 window마다 limit개를 채우며, policy 서비스가 넘긴 키가 없는 요청은 세지 않는다", func(t *testing.T) {
		f := IdentifierLimit(3, 30*time.Second)
		require.Equal(t, IdentifierLimitName, f.GetName())
		c := localRateLimitConfig(t, f)
		require.Equal(t, uint32(layout.IdentifierLimitKeys), c.GetMaxDynamicDescriptors().GetValue())
		require.Len(t, c.GetDescriptors(), 1)
		d := c.GetDescriptors()[0]
		require.Len(t, d.GetEntries(), 1)
		require.Equal(t, IdentifierLimitName, d.GetEntries()[0].GetKey())
		require.Empty(t, d.GetEntries()[0].GetValue(), "키마다 따로 센다")
		require.Equal(t, uint32(3), d.GetTokenBucket().GetMaxTokens())
		require.Equal(t, uint32(3), d.GetTokenBucket().GetTokensPerFill().GetValue())
		require.Equal(t, 30*time.Second, d.GetTokenBucket().GetFillInterval().AsDuration())
		actions := c.GetRateLimits()[0].GetActions()
		require.Len(t, actions, 1)
		m := actions[0].GetMetadata()
		require.Equal(t, routev3.RateLimit_Action_MetaData_DYNAMIC, m.GetSource())
		require.Equal(t, layout.IdentifierLimitNamespace, m.GetMetadataKey().GetKey())
		require.Equal(t, layout.IdentifierLimitKey, m.GetMetadataKey().GetPath()[0].GetKey())
		require.Equal(t, IdentifierLimitName, m.GetDescriptorKey())
		require.False(t, m.GetSkipIfAbsent())
		require.Empty(t, m.GetDefaultValue())
	})
}

func TestRateLimitedReply(t *testing.T) {
	mappers := RateLimitedReply().GetMappers()
	require.Len(t, mappers, 1)
	t.Run("요청 제한 필터가 거절한 응답만 바꾼다", func(t *testing.T) {
		var cel celv3.ExpressionFilter
		require.NoError(t, mappers[0].GetFilter().GetExtensionFilter().GetTypedConfig().UnmarshalTo(&cel))
		require.Equal(t, "response.code_details == 'local_rate_limited'", cel.GetExpression())
		require.Nil(t, mappers[0].GetStatusCode(), "상태는 필터의 429를 그대로 쓴다")
	})
	t.Run("본문은 retry_after 자리에 Retry-After 값을 넣은 apierror.RateLimited이고 형식은 JSON이다", func(t *testing.T) {
		require.Equal(t, []string{"RateLimited"}, apierror.Envoy)
		format := mappers[0].GetBodyFormatOverride()
		require.Equal(t, "application/json", format.GetContentType())
		body := format.GetTextFormatSource().GetInlineString()
		require.Equal(t, 1, strings.Count(body, "%RESP(RETRY-AFTER)%"), body)
		require.Equal(t, apierror.RateLimited.Response(12).Body, strings.Replace(body, "%RESP(RETRY-AFTER)%", "12", 1))
	})
}
