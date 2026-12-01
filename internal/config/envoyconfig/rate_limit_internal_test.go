package envoyconfig

import (
	"strings"
	"testing"
	"time"

	celv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/access_loggers/filters/cel/v3"
	localratelimitv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/local_ratelimit/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

var testRateLimit = &RateLimit{PerAddress: 7, Window: 30 * time.Second}

func filterNames(manager *hcmv3.HttpConnectionManager) []string {
	var names []string
	for _, f := range manager.GetHttpFilters() {
		names = append(names, f.GetName())
	}
	return names
}

func addressLimitConfig(t *testing.T, manager *hcmv3.HttpConnectionManager) *localratelimitv3.LocalRateLimit {
	t.Helper()
	for _, f := range manager.GetHttpFilters() {
		if f.GetName() == addressLimitFilter {
			var c localratelimitv3.LocalRateLimit
			require.NoError(t, f.GetTypedConfig().UnmarshalTo(&c))
			return &c
		}
	}
	require.Fail(t, "요청 제한 필터가 없음", "필터 %v", filterNames(manager))
	return nil
}

// limitedRouteNames는 요청 제한 표시가 있는 경로의 클러스터와 일치 조건이다.
func limitedRoutes(s Settings) []string {
	var limited []string
	for _, r := range routes(s).GetVirtualHosts()[0].GetRoutes() {
		if r.GetMetadata().GetFilterMetadata()[limitMetadata].GetFields()[limitKey].GetStringValue() == addressLimitFilter {
			limited = append(limited, r.GetRoute().GetCluster()+" "+r.GetMatch().String())
		}
	}
	return limited
}

func TestAddressLimit(t *testing.T) {
	t.Run("요청 제한을 끄면 필터, 응답 본문 설정, 경로 표시가 없다", func(t *testing.T) {
		manager := publicManager(t, Settings{})
		require.NotContains(t, filterNames(manager), addressLimitFilter)
		require.Nil(t, manager.GetLocalReplyConfig())
		require.Empty(t, limitedRoutes(Settings{}))
	})
	t.Run("요청 제한 필터는 본문을 모으는 필터 다음, policy 서비스에 묻는 필터 앞에 있다", func(t *testing.T) {
		names := filterNames(publicManager(t, Settings{RateLimit: testRateLimit, CORSOrigins: []string{"https://a.example.com"}}))
		at := func(name string) int {
			for i, n := range names {
				if n == name {
					return i
				}
			}
			require.Fail(t, "필터가 없음", "%s, 필터 %v", name, names)
			return -1
		}
		require.Equal(t, at(bufferFilter)+1, at(addressLimitFilter), "필터 %v", names)
		require.Equal(t, at(addressLimitFilter)+1, at(extProcFilter), "필터 %v", names)
		require.Less(t, at(corsFilter), at(addressLimitFilter), "필터 %v", names)
	})
	t.Run("주소와 메서드마다 PerAddress개를 모아 두고 Window마다 PerAddress개를 채우며 Retry-After만 붙인다", func(t *testing.T) {
		c := addressLimitConfig(t, publicManager(t, Settings{RateLimit: testRateLimit}))
		require.Equal(t, uint32(100), c.GetFilterEnabled().GetDefaultValue().GetNumerator())
		require.Equal(t, uint32(100), c.GetFilterEnforced().GetDefaultValue().GetNumerator())
		require.True(t, c.GetEnableRetryAfterHeader())
		require.Zero(t, c.GetEnableXRatelimitHeaders())
		require.Nil(t, c.GetTokenBucket(), "표시가 없는 요청은 세지 않는다")
		require.Equal(t, uint32(layout.AddressLimitAddresses), c.GetMaxDynamicDescriptors().GetValue())
		var methods []string
		for _, d := range c.GetDescriptors() {
			entries := d.GetEntries()
			require.Len(t, entries, 3)
			require.Equal(t, limitKey, entries[0].GetKey())
			require.Equal(t, addressLimitFilter, entries[0].GetValue())
			require.Equal(t, "method", entries[1].GetKey())
			require.Equal(t, "remote_address", entries[2].GetKey())
			require.Empty(t, entries[2].GetValue(), "주소마다 따로 센다")
			methods = append(methods, entries[1].GetValue())
			require.Equal(t, uint32(7), d.GetTokenBucket().GetMaxTokens())
			require.Equal(t, uint32(7), d.GetTokenBucket().GetTokensPerFill().GetValue())
			require.Equal(t, 30*time.Second, d.GetTokenBucket().GetFillInterval().AsDuration())
		}
		require.ElementsMatch(t, []string{"GET", "POST", "PUT", "PATCH", "DELETE"}, methods)
		actions := c.GetRateLimits()[0].GetActions()
		require.Len(t, actions, 3)
		require.Equal(t, limitMetadata, actions[0].GetMetadata().GetMetadataKey().GetKey())
		require.False(t, actions[0].GetMetadata().GetSkipIfAbsent(), "표시가 없는 경로는 세지 않는다")
		require.Equal(t, ":method", actions[1].GetRequestHeaders().GetHeaderName())
		require.NotNil(t, actions[2].GetRemoteAddress())
	})
	t.Run("설정 변경 제출 경로와 policy 서비스가 검사하는 Kratos 경로에만 표시가 있다", func(t *testing.T) {
		s := Settings{RateLimit: testRateLimit, AdminJWT: &AdminJWT{
			Issuer: "https://i.example.com", JWKSURI: "https://i.example.com/jwks", Audience: "a", Subjects: []string{"s"},
		}}
		limited := limitedRoutes(s)
		require.Len(t, limited, 2, "표시가 있는 경로 %v", limited)
		require.Equal(t, settingsSubmitRoute().GetMatch().String(), strings.TrimPrefix(limited[0], kratosName+" "))
		require.Equal(t, kratosRoute().GetMatch().String(), strings.TrimPrefix(limited[1], kratosName+" "))
	})
}

func TestRateLimitedReply(t *testing.T) {
	mappers := publicManager(t, Settings{RateLimit: testRateLimit}).GetLocalReplyConfig().GetMappers()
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
