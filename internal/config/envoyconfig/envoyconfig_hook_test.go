package envoyconfig_test

import (
	"maps"
	"slices"
	"testing"

	bootstrapv3 "github.com/envoyproxy/go-control-plane/envoy/config/bootstrap/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
)

// extProcTargets는 s로 생성한 리스너의 이름마다 ext_proc 필터가 묻는 클러스터다.
func extProcTargets(t *testing.T, s envoyconfig.Settings) map[string]string {
	t.Helper()
	targets := map[string]string{}
	for _, m := range renderedManagers(t, s) {
		for _, f := range m.GetHttpFilters() {
			var p extprocv3.ExternalProcessor
			if f.GetTypedConfig().MessageIs(&p) {
				require.NoError(t, f.GetTypedConfig().UnmarshalTo(&p))
				targets[m.GetStatPrefix()] = p.GetGrpcService().GetEnvoyGrpc().GetClusterName()
			}
		}
	}
	return targets
}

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

			askers := extProcTargets(t, s)
			for listener, target := range askers {
				require.Equal(t, listener == "kratos_hook", target == "hook_client", "%s 리스너의 ext_proc 대상 %s", listener, target)
			}
			require.Equal(t, hooked, askers["kratos_hook"] == "hook_client", "훅 리스너의 ext_proc 대상")
			_, inAlive := aliveFilter(t, s).GetClusterMinHealthyPercentages()["hook_client"]
			require.Equal(t, hooked, inAlive, "/health/alive가 보는 hook_client")
		})
	}
}
