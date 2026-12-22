package envoyconfig_test

import (
	"maps"
	"regexp"
	"slices"
	"testing"

	bootstrapv3 "github.com/envoyproxy/go-control-plane/envoy/config/bootstrap/v3"
	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	healthcheckv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/health_check/v3"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// healthFilters는 s로 생성한 리스너의 이름마다 그 리스너의 상태 확인 필터 설정이다.
func healthFilters(t *testing.T, s envoyconfig.Settings) map[string]*healthcheckv3.HealthCheck {
	t.Helper()
	found := map[string]*healthcheckv3.HealthCheck{}
	for _, m := range renderedManagers(t, s) {
		for _, f := range m.GetHttpFilters() {
			var h healthcheckv3.HealthCheck
			if f.GetTypedConfig().MessageIs(&h) {
				require.NoError(t, f.GetTypedConfig().UnmarshalTo(&h))
				require.NotContains(t, found, m.GetStatPrefix(), "리스너마다 상태 확인 필터는 하나다")
				found[m.GetStatPrefix()] = &h
			}
		}
	}
	return found
}

// aliveFilter는 s로 생성한 공개 리스너의 상태 확인 필터 설정이다.
func aliveFilter(t *testing.T, s envoyconfig.Settings) *healthcheckv3.HealthCheck {
	t.Helper()
	h := healthFilters(t, s)["ingress"]
	require.NotNil(t, h, "공개 리스너의 상태 확인 필터")
	return h
}

// requireAlivePath는 s로 생성한 상태 확인 필터가 정확히 /health/alive인 경로에만 쿼리 문자열과 상관없이 직접 답하는지 확인한다.
func requireAlivePath(t *testing.T, s envoyconfig.Settings) {
	t.Helper()
	h := aliveFilter(t, s)
	require.False(t, h.GetPassThroughMode().GetValue(), "pass_through_mode")
	require.Len(t, h.GetHeaders(), 1)
	require.Equal(t, ":path", h.GetHeaders()[0].GetName())
	re := regexp.MustCompile("^(?:" + h.GetHeaders()[0].GetStringMatch().GetSafeRegex().GetRegex() + ")$")
	for _, path := range []string{"/health/alive", "/health/alive?x=1", "/health/alive?"} {
		require.True(t, re.MatchString(path), path)
	}
	for _, path := range []string{
		"/health/alive/", "/health/alivex", "/HEALTH/ALIVE", "/health/ready", "/healthz", "/x/health/alive",
		"/identity/health/alive",
	} {
		require.False(t, re.MatchString(path), path)
	}
}

// checkedClusters는 s로 생성한 설정에서 능동 검사를 하는 클러스터의 이름이다. HTTP 검사의 경로가 /health/alive인지도 확인한다.
func checkedClusters(t *testing.T, s envoyconfig.Settings) []string {
	t.Helper()
	out, err := envoyconfig.Render(s)
	require.NoError(t, err)
	var b bootstrapv3.Bootstrap
	require.NoError(t, protojson.Unmarshal(out, &b))
	var checked []string
	for _, c := range b.GetStaticResources().GetClusters() {
		for _, check := range c.GetHealthChecks() {
			checked = append(checked, c.GetName())
			if hc := check.GetHttpHealthCheck(); hc != nil {
				require.Equal(t, "/health/alive", hc.GetPath(), "%s 클러스터의 검사 경로", c.GetName())
			}
		}
	}
	return checked
}

func TestAlive(t *testing.T) {
	settings := maps.Clone(variants)
	settings["deploy"] = envoyconfig.Settings{RateLimit: &envoyconfig.DefaultRateLimit}
	for name, s := range settings {
		t.Run(name+" 조합의 상태 확인 필터는 경로가 정확히 /health/alive인 요청에 쿼리 문자열과 상관없이 직접 답한다", func(t *testing.T) {
			requireAlivePath(t, s)
		})
		t.Run(name+" 조합의 /health/alive는 능동 검사를 하는 클러스터를 모두 보고, HTTP 검사는 GET /health/alive다", func(t *testing.T) {
			checked := checkedClusters(t, s)
			targets := aliveFilter(t, s).GetClusterMinHealthyPercentages()
			require.ElementsMatch(t, checked, slices.Collect(maps.Keys(targets)))
			for cluster, p := range targets {
				require.InDelta(t, 100, p.GetValue(), 0, "%s 클러스터의 정상 호스트 비율", cluster)
			}
		})
	}
}

func TestAliveSmokescreen(t *testing.T) {
	for name, s := range variants {
		t.Run(name+" 조합은 CLIENT_ID_METADATA_ENABLED일 때만 Smokescreen이 연결을 받는지 검사해 /health/alive에 넣는다", func(t *testing.T) {
			out, err := envoyconfig.Render(s)
			require.NoError(t, err)
			var b bootstrapv3.Bootstrap
			require.NoError(t, protojson.Unmarshal(out, &b))
			i := slices.IndexFunc(b.GetStaticResources().GetClusters(), func(c *clusterv3.Cluster) bool {
				return c.GetName() == "smokescreen"
			})
			_, inAlive := aliveFilter(t, s).GetClusterMinHealthyPercentages()["smokescreen"]
			if !s.ClientIDMetadata {
				require.Equal(t, -1, i, "smokescreen 클러스터")
				require.False(t, inAlive, "/health/alive의 smokescreen")
				return
			}
			require.NotEqual(t, -1, i, "smokescreen 클러스터")
			require.True(t, inAlive, "/health/alive의 smokescreen")
			c := b.GetStaticResources().GetClusters()[i]
			address := c.GetLoadAssignment().GetEndpoints()[0].GetLbEndpoints()[0].GetEndpoint().GetAddress().GetSocketAddress()
			require.Equal(t, layout.ProxyHost, address.GetAddress())
			require.Equal(t, uint32(layout.ProxyPort), address.GetPortValue())
			require.Len(t, c.GetHealthChecks(), 1)
			tcp := c.GetHealthChecks()[0].GetTcpHealthCheck()
			require.NotNil(t, tcp, "TCP 검사")
			require.Nil(t, tcp.GetSend(), "연결만 하고 보내는 내용이 없다")
			require.Empty(t, tcp.GetReceive(), "연결만 하고 기다리는 응답이 없다")
		})
	}
}
