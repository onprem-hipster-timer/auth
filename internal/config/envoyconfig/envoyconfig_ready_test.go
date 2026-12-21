package envoyconfig_test

import (
	"maps"
	"regexp"
	"strings"
	"testing"
	"time"

	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	rbacv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/rbac/v3"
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

func TestReady(t *testing.T) {
	settings := maps.Clone(variants)
	settings["deploy"] = envoyconfig.Settings{RateLimit: &envoyconfig.DefaultRateLimit}
	for name, s := range settings {
		t.Run(name+" 조합은 경로가 /health/ready인 요청을 쿼리 문자열과 상관없이 Hydra가 아닌 인가 서비스로 보낸다", func(t *testing.T) {
			r := readyRoute(t, s)
			require.Equal(t, "/health/ready", r.GetMatch().GetPath(), "경로 %v", r)
			require.Empty(t, r.GetMatch().GetHeaders(), "경로 %v", r)
			require.Equal(t, "consent", r.GetRoute().GetCluster())
			require.Empty(t, r.GetRoute().GetPrefixRewrite())
			require.Nil(t, r.GetRoute().GetRegexRewrite())
		})
		t.Run(name+" 조합의 /health/ready는 HEALTH_READY_TIMEOUT보다 1초 더 기다린다", func(t *testing.T) {
			want := 5*time.Second + time.Second
			if s.ReadyTimeout != 0 {
				want = s.ReadyTimeout + time.Second
			}
			require.Equal(t, want, readyRoute(t, s).GetRoute().GetTimeout().AsDuration())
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
