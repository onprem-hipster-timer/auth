package envoyconfig_test

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	extauthzv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_authz/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	localratelimitv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/local_ratelimit/v3"
	rbacv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/rbac/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
)

// mayMatch는 경로 path(쿼리 문자열 없음)가 r에 맞을 수 있는지다. 헤더 조건은 보지 않는다.
func mayMatch(r *routev3.Route, path string) bool {
	m := r.GetMatch()
	prefix, exact := m.GetPrefix(), m.GetPath()
	if m.GetCaseSensitive() != nil && !m.GetCaseSensitive().GetValue() {
		path, prefix, exact = strings.ToLower(path), strings.ToLower(prefix), strings.ToLower(exact)
	}
	switch {
	case prefix != "":
		return strings.HasPrefix(path, prefix)
	case exact != "":
		return path == exact
	case m.GetSafeRegex() != nil:
		return regexp.MustCompile("^(?:" + m.GetSafeRegex().GetRegex() + ")$").MatchString(path)
	}
	return true
}

// readyRoute는 s로 생성한 공개 리스너에서 /health/ready 요청이 처음 맞는 경로다.
func readyRoute(t *testing.T, s envoyconfig.Settings) *routev3.Route {
	t.Helper()
	m := renderedManagers(t, s)[0]
	require.Equal(t, "ingress", m.GetStatPrefix())
	for _, r := range m.GetRouteConfig().GetVirtualHosts()[0].GetRoutes() {
		if mayMatch(r, "/health/ready") {
			return r
		}
	}
	require.Fail(t, "/health/ready에 맞는 경로가 없음")
	return nil
}

// requireReadyCheck는 m의 ext_authz 필터 name이 /health/ready 요청만 target 클러스터에 묻고 timeout 안에 200을 받지 못하면
// 503으로 답하는지 확인한다.
func requireReadyCheck(t *testing.T, m *hcmv3.HttpConnectionManager, name, target string, timeout time.Duration) {
	t.Helper()
	at := slices.IndexFunc(m.GetHttpFilters(), func(f *hcmv3.HttpFilter) bool { return f.GetName() == name })
	require.NotEqual(t, -1, at, "%s 필터", name)
	filter := m.GetHttpFilters()[at]
	var authz extauthzv3.ExtAuthz
	require.NoError(t, filter.GetTypedConfig().UnmarshalTo(&authz))
	require.True(t, filter.GetDisabled(), "경로 설정이 없는 경로에서는 꺼져 있다")
	require.Equal(t, target, authz.GetHttpService().GetServerUri().GetCluster())
	require.Equal(t, timeout, authz.GetHttpService().GetServerUri().GetTimeout().AsDuration())
	require.Empty(t, authz.GetHttpService().GetPathPrefix())
	require.Equal(t, typev3.StatusCode_ServiceUnavailable, authz.GetStatusOnError().GetCode())
	require.False(t, authz.GetFailureModeAllow())
	require.Equal(t, "authorization", authz.GetDisallowedHeaders().GetPatterns()[0].GetExact())
	for _, r := range m.GetRouteConfig().GetVirtualHosts()[0].GetRoutes() {
		_, enabled := r.GetTypedPerFilterConfig()[name]
		require.Equal(t, r.GetMatch().GetPath() == "/health/ready", enabled, "경로 %v", r)
	}
}

func TestReady(t *testing.T) {
	settings := maps.Clone(variants)
	settings["deploy"] = envoyconfig.Settings{RateLimit: &envoyconfig.DefaultRateLimit}
	for name, s := range settings {
		timeout := cmp.Or(s.ReadyTimeout, 5*time.Second)
		t.Run(name+" 조합은 경로가 /health/ready인 요청을 쿼리 문자열과 상관없이 Hydra로 보내고 HEALTH_READY_TIMEOUT까지 기다린다", func(t *testing.T) {
			r := readyRoute(t, s)
			require.Equal(t, "/health/ready", r.GetMatch().GetPath(), "경로 %v", r)
			require.Empty(t, r.GetMatch().GetHeaders(), "경로 %v", r)
			require.Equal(t, "hydra", r.GetRoute().GetCluster())
			require.Empty(t, r.GetRoute().GetPrefixRewrite())
			require.Nil(t, r.GetRoute().GetRegexRewrite())
			require.Equal(t, timeout, r.GetRoute().GetTimeout().AsDuration())
		})
		t.Run(name+" 조합은 /health/ready 요청만 Kratos에 먼저 묻고, HEALTH_READY_TIMEOUT 안에 200을 받지 못하면 503으로 답한다", func(t *testing.T) {
			requireReadyCheck(t, renderedManagers(t, s)[0], "ready_kratos", "kratos", timeout)
		})
		t.Run(name+" 조합은 /health/ready 요청만 alive 내부 리스너에 묻고, 200을 받지 못하면 503으로 답한다", func(t *testing.T) {
			requireReadyCheck(t, renderedManagers(t, s)[0], "ready_alive", "alive", timeout)
		})
		t.Run(name+" 조합의 /health/ready는 policy 서비스, 앞단 프록시 확인, 주소별 요청 제한을 거치지 않는다", func(t *testing.T) {
			r := readyRoute(t, s)
			var p extprocv3.ExtProcPerRoute
			require.NoError(t, r.GetTypedPerFilterConfig()["envoy.filters.http.ext_proc"].UnmarshalTo(&p))
			require.True(t, p.GetDisabled())
			origin, ok := r.GetTypedPerFilterConfig()["origin"]
			require.Equal(t, s.OriginHeader != "", ok, "앞단 프록시 확인을 끄는 설정")
			if ok {
				var rbac rbacv3.RBACPerRoute
				require.NoError(t, origin.UnmarshalTo(&rbac))
				require.Nil(t, rbac.GetRbac(), "RBAC 규칙이 없는 경로 설정은 그 경로에서 필터를 끈다")
			}
			require.Nil(t, r.GetMetadata(), "주소별 요청 제한 표시")
		})
	}
}

func TestReadyLimit(t *testing.T) {
	settings := maps.Clone(variants)
	settings["deploy"] = envoyconfig.Settings{RateLimit: &envoyconfig.DefaultRateLimit}
	for name, s := range settings {
		m := renderedManagers(t, s)[0]
		names := make([]string, 0, len(m.GetHttpFilters()))
		for _, f := range m.GetHttpFilters() {
			names = append(names, f.GetName())
		}
		at := slices.Index(names, "ready_limit")
		t.Run(name+" 조합은 모든 클라이언트의 /health/ready 요청을 합해 5번까지 연달아 받고 1초마다 한 번씩 다시 채운다", func(t *testing.T) {
			require.NotEqual(t, -1, at, "필터 %v", names)
			var c localratelimitv3.LocalRateLimit
			require.NoError(t, m.GetHttpFilters()[at].GetTypedConfig().UnmarshalTo(&c))
			require.Equal(t, uint32(5), c.GetTokenBucket().GetMaxTokens())
			require.Equal(t, uint32(1), c.GetTokenBucket().GetTokensPerFill().GetValue())
			require.Equal(t, time.Second, c.GetTokenBucket().GetFillInterval().AsDuration())
			require.Equal(t, uint32(100), c.GetFilterEnabled().GetDefaultValue().GetNumerator())
			require.Equal(t, uint32(100), c.GetFilterEnforced().GetDefaultValue().GetNumerator())
			require.Empty(t, c.GetDescriptors(), "주소 등으로 나누어 세지 않는다")
			require.False(t, c.GetLocalRateLimitPerDownstreamConnection(), "연결마다 따로 세지 않는다")
		})
		t.Run(name+" 조합은 /health/ready 요청만 세고, 그다음 alive 내부 리스너, Kratos 순서로 묻는다", func(t *testing.T) {
			alive, kratos := slices.Index(names, "ready_alive"), slices.Index(names, "ready_kratos")
			require.IsIncreasing(t, []int{at, alive, kratos}, "필터 %v", names)
			require.True(t, m.GetHttpFilters()[at].GetDisabled(), "경로 설정이 없는 경로에서는 꺼져 있다")
			for _, r := range m.GetRouteConfig().GetVirtualHosts()[0].GetRoutes() {
				perRoute, enabled := r.GetTypedPerFilterConfig()["ready_limit"]
				require.Equal(t, r.GetMatch().GetPath() == "/health/ready", enabled, "경로 %v", r)
				if enabled {
					var c routev3.FilterConfig
					require.NoError(t, perRoute.UnmarshalTo(&c))
					require.False(t, c.GetDisabled())
					require.Empty(t, c.GetConfig().GetTypeUrl(), "필터의 버킷을 그대로 쓴다")
				}
			}
		})
	}
}

func TestFromEnvReadyTimeout(t *testing.T) {
	t.Run("HEALTH_READY_TIMEOUT가 없으면 5초다", func(t *testing.T) {
		setEnv(t, nil)
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.Equal(t, 5*time.Second, s.ReadyTimeout)
	})
	t.Run("HEALTH_READY_TIMEOUT를 읽는다", func(t *testing.T) {
		setEnv(t, map[string]string{"HEALTH_READY_TIMEOUT": "1500ms"})
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.Equal(t, 1500*time.Millisecond, s.ReadyTimeout)
	})
	for _, value := range []string{"abc", "0s", "-1s", "31s"} {
		t.Run("HEALTH_READY_TIMEOUT가 "+value+"이면 이름을 적은 오류다", func(t *testing.T) {
			setEnv(t, map[string]string{"HEALTH_READY_TIMEOUT": value})
			_, err := envoyconfig.FromEnv()
			require.ErrorContains(t, err, "HEALTH_READY_TIMEOUT")
		})
	}
}
