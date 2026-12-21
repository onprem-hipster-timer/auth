package envoyconfig_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	bootstrapv3 "github.com/envoyproxy/go-control-plane/envoy/config/bootstrap/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	healthcheckv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/health_check/v3"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
)

func TestHookTokenService(t *testing.T) {
	settings := maps.Clone(variants)
	settings["deploy"] = envoyconfig.Settings{RateLimit: &envoyconfig.DefaultRateLimit}
	for name, s := range settings {
		t.Run(name+" 조합은 훅 토큰을 Envoy가 받지 않고, 훅 리스너를 두면 훅 리스너만 hook-client에 묻는다", func(t *testing.T) {
			out, err := envoyconfig.Render(s)
			require.NoError(t, err)
			for _, absent := range []string{"credential_injector", "injected_credentials", "sdsConfig", "client-secret"} {
				require.NotContains(t, string(out), absent)
			}
			var b bootstrapv3.Bootstrap
			require.NoError(t, protojson.Unmarshal(out, &b))
			require.Nil(t, b.GetNode(), "노드 id")

			hooked := s.KratosHook != nil
			var clusters []string
			for _, c := range b.GetStaticResources().GetClusters() {
				clusters = append(clusters, c.GetName())
			}
			require.Equal(t, hooked, slices.Contains(clusters, "hook_client"), "hook_client 클러스터")

			askers := map[string]string{}
			var healthTargets []string
			for _, m := range renderedManagers(t, s) {
				for _, f := range m.GetHttpFilters() {
					var p extprocv3.ExternalProcessor
					if f.GetTypedConfig().MessageIs(&p) {
						require.NoError(t, f.GetTypedConfig().UnmarshalTo(&p))
						askers[m.GetStatPrefix()] = p.GetGrpcService().GetEnvoyGrpc().GetClusterName()
					}
					var h healthcheckv3.HealthCheck
					if f.GetTypedConfig().MessageIs(&h) {
						require.NoError(t, f.GetTypedConfig().UnmarshalTo(&h))
						healthTargets = append(healthTargets, strings.Join(slices.Sorted(maps.Keys(h.GetClusterMinHealthyPercentages())), ","))
					}
				}
			}
			for listener, target := range askers {
				require.Equal(t, listener == "kratos_hook", target == "hook_client", "%s 리스너의 ext_proc 대상 %s", listener, target)
			}
			require.Equal(t, hooked, askers["kratos_hook"] == "hook_client", "훅 리스너의 ext_proc 대상")
			want := "consent,hydra,kratos,policy"
			if hooked {
				want = "consent,hook_client,hydra,kratos,policy"
			}
			require.Equal(t, []string{want}, healthTargets, "/health/alive가 보는 클러스터")
		})
	}
}
