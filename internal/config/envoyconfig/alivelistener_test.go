package envoyconfig_test

import (
	"maps"
	"testing"

	bootstrapv3 "github.com/envoyproxy/go-control-plane/envoy/config/bootstrap/v3"
	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	listenerv3 "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
)

// aliveTarget은 s로 생성한 설정의 alive 리스너와 alive 클러스터다.
func aliveTarget(t *testing.T, s envoyconfig.Settings) (*listenerv3.Listener, *clusterv3.Cluster) {
	t.Helper()
	out, err := envoyconfig.Render(s)
	require.NoError(t, err)
	var b bootstrapv3.Bootstrap
	require.NoError(t, protojson.Unmarshal(out, &b))
	var listener *listenerv3.Listener
	for _, l := range b.GetStaticResources().GetListeners() {
		if l.GetName() == "alive" {
			listener = l
		}
	}
	var cluster *clusterv3.Cluster
	for _, c := range b.GetStaticResources().GetClusters() {
		if c.GetName() == "alive" {
			cluster = c
		}
	}
	require.NotNil(t, listener, "alive 리스너")
	require.NotNil(t, cluster, "alive 클러스터")
	return listener, cluster
}

func TestAliveListener(t *testing.T) {
	settings := maps.Clone(variants)
	settings["deploy"] = envoyconfig.Settings{RateLimit: &envoyconfig.DefaultRateLimit}
	for name, s := range settings {
		t.Run(name+" 조합의 alive 리스너는 포트를 열지 않고 alive 클러스터로만 연결한다", func(t *testing.T) {
			listener, cluster := aliveTarget(t, s)
			require.NotNil(t, listener.GetInternalListener())
			require.Nil(t, listener.GetAddress())
			address := cluster.GetLoadAssignment().GetEndpoints()[0].GetLbEndpoints()[0].GetEndpoint().GetAddress()
			require.Equal(t, listener.GetName(), address.GetEnvoyInternalAddress().GetServerListenerName())
		})
		t.Run(name+" 조합의 alive 리스너는 경로와 상관없이 /health/alive와 같은 클러스터의 상태로 답한다", func(t *testing.T) {
			filters := healthFilters(t, s)
			require.Len(t, filters, 2, "상태 확인 필터를 둔 리스너")
			require.Empty(t, filters["alive"].GetHeaders(), "요청 조건")
			require.False(t, filters["alive"].GetPassThroughMode().GetValue(), "pass_through_mode")
			want, got := filters["ingress"].GetClusterMinHealthyPercentages(), filters["alive"].GetClusterMinHealthyPercentages()
			require.Len(t, got, len(want))
			for cluster, p := range want {
				require.InDelta(t, p.GetValue(), got[cluster].GetValue(), 0, "%s 클러스터의 정상 호스트 비율", cluster)
			}
		})
		t.Run(name+" 조합의 어떤 리스너도 요청을 alive 클러스터로 전달하지 않는다", func(t *testing.T) {
			for _, m := range renderedManagers(t, s) {
				for _, host := range m.GetRouteConfig().GetVirtualHosts() {
					for _, r := range host.GetRoutes() {
						require.NotEqual(t, "alive", r.GetRoute().GetCluster(), "%s 리스너의 경로 %v", m.GetStatPrefix(), r)
					}
				}
			}
		})
	}
}
