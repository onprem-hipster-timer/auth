package envoyconfig_test

import (
	"maps"
	"regexp"
	"slices"
	"testing"

	bootstrapv3 "github.com/envoyproxy/go-control-plane/envoy/config/bootstrap/v3"
	healthcheckv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/health_check/v3"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
)

// aliveFilter는 s로 생성한 공개 리스너의 상태 확인 필터 설정이다.
func aliveFilter(t *testing.T, s envoyconfig.Settings) *healthcheckv3.HealthCheck {
	t.Helper()
	var found []*healthcheckv3.HealthCheck
	for _, m := range renderedManagers(t, s) {
		for _, f := range m.GetHttpFilters() {
			var h healthcheckv3.HealthCheck
			if f.GetTypedConfig().MessageIs(&h) {
				require.NoError(t, f.GetTypedConfig().UnmarshalTo(&h))
				require.Equal(t, "ingress", m.GetStatPrefix(), "상태 확인 필터를 둔 리스너")
				found = append(found, &h)
			}
		}
	}
	require.Len(t, found, 1, "상태 확인 필터 수")
	return found[0]
}

func TestAlive(t *testing.T) {
	settings := maps.Clone(variants)
	settings["deploy"] = envoyconfig.Settings{RateLimit: &envoyconfig.DefaultRateLimit}
	for name, s := range settings {
		t.Run(name+" 조합의 상태 확인 필터는 경로가 정확히 /health/alive인 요청에 쿼리 문자열과 상관없이 직접 답한다", func(t *testing.T) {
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
		})
		t.Run(name+" 조합의 /health/alive는 능동 검사를 하는 클러스터를 모두 보고, HTTP 검사는 GET /health/alive다", func(t *testing.T) {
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
			targets := aliveFilter(t, s).GetClusterMinHealthyPercentages()
			require.ElementsMatch(t, checked, slices.Collect(maps.Keys(targets)))
			for cluster, p := range targets {
				require.InDelta(t, 100, p.GetValue(), 0, "%s 클러스터의 정상 호스트 비율", cluster)
			}
		})
	}
}
