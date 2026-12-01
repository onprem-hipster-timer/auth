package envoyconfig

import (
	"testing"
	"time"

	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	localratelimitv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/local_ratelimit/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func filterConfig[T any, P interface {
	*T
	proto.Message
}](t *testing.T, manager *hcmv3.HttpConnectionManager, name string) P {
	t.Helper()
	for _, f := range manager.GetHttpFilters() {
		if f.GetName() == name {
			c := P(new(T))
			require.NoError(t, f.GetTypedConfig().UnmarshalTo(c))
			return c
		}
	}
	require.Fail(t, "필터가 없음", "%s, 필터 %v", name, filterNames(manager))
	return nil
}

func TestIdentifierLimit(t *testing.T) {
	rl := &RateLimit{PerAddress: 7, PerIdentifier: 3, Window: 30 * time.Second}
	t.Run("요청 제한을 끄면 식별자 필터가 없고 ext_proc는 동적 메타데이터를 받지 않는다", func(t *testing.T) {
		manager := publicManager(t, Settings{})
		require.NotContains(t, filterNames(manager), identifierLimitFilter)
		require.Nil(t, filterConfig[extprocv3.ExternalProcessor](t, manager, extProcFilter).GetMetadataOptions())
	})
	t.Run("식별자 필터는 policy 서비스에 묻는 필터 바로 다음, router 앞에 있고 주소 필터와 따로 센다", func(t *testing.T) {
		names := filterNames(publicManager(t, Settings{RateLimit: rl}))
		require.Equal(t, []string{addressLimitFilter, extProcFilter, identifierLimitFilter, "envoy.filters.http.router"}, names[len(names)-4:])
	})
	t.Run("ext_proc는 policy 서비스가 넘긴 식별자 키의 이름공간만 받는다", func(t *testing.T) {
		p := filterConfig[extprocv3.ExternalProcessor](t, publicManager(t, Settings{RateLimit: rl}), extProcFilter)
		require.Equal(t, []string{layout.IdentifierLimitNamespace}, p.GetMetadataOptions().GetReceivingNamespaces().GetUntyped())
		require.Empty(t, p.GetMetadataOptions().GetReceivingNamespaces().GetTyped())
	})
	t.Run("키마다 PerIdentifier개를 모아 두고 Window마다 PerIdentifier개를 채우며, 키가 없는 요청은 세지 않는다", func(t *testing.T) {
		c := filterConfig[localratelimitv3.LocalRateLimit](t, publicManager(t, Settings{RateLimit: rl}), identifierLimitFilter)
		require.Equal(t, identifierLimitFilter, c.GetStatPrefix())
		require.Equal(t, uint32(100), c.GetFilterEnforced().GetDefaultValue().GetNumerator())
		require.True(t, c.GetEnableRetryAfterHeader())
		require.Zero(t, c.GetEnableXRatelimitHeaders())
		require.Nil(t, c.GetTokenBucket())
		require.Equal(t, uint32(layout.IdentifierLimitKeys), c.GetMaxDynamicDescriptors().GetValue())
		require.Len(t, c.GetDescriptors(), 1)
		d := c.GetDescriptors()[0]
		require.Len(t, d.GetEntries(), 1)
		require.Equal(t, identifierLimitFilter, d.GetEntries()[0].GetKey())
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
		require.Equal(t, identifierLimitFilter, m.GetDescriptorKey())
		require.False(t, m.GetSkipIfAbsent())
		require.Empty(t, m.GetDefaultValue())
	})
}
