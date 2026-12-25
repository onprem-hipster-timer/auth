package route

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/cluster"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/httpfilter"
)

// routeOf는 host의 경로 중 path를 받는 첫 경로다. 헤더 조건이 있는 경로는 건너뛴다.
func routeOf(t *testing.T, host *routev3.VirtualHost, path string) *routev3.Route {
	t.Helper()
	for _, r := range host.GetRoutes() {
		m := r.GetMatch()
		if len(m.GetHeaders()) > 0 {
			continue
		}
		switch {
		case m.GetSafeRegex() != nil:
			if regexp.MustCompile("^(?:" + m.GetSafeRegex().GetRegex() + ")$").MatchString(path) {
				return r
			}
		case m.GetPath() != "":
			if m.GetPath() == path {
				return r
			}
		case strings.HasPrefix(path, m.GetPrefix()):
			return r
		}
	}
	require.Fail(t, "경로를 받는 곳이 없음", path)
	return nil
}

// skipsPolicy는 r이 policy 서비스를 거치지 않는 경로인지 답한다.
func skipsPolicy(r *routev3.Route) bool {
	return proto.Equal(httpfilter.ExtProcDisabled(), r.GetTypedPerFilterConfig()[httpfilter.ExtProcName])
}

// rewritten은 routes 중 policy 서비스를 거쳐 Hydra로 가는 경로다.
func rewritten(routes []*routev3.Route) (list []*routev3.Route) {
	for _, r := range routes {
		if r.GetRoute().GetCluster() == cluster.HydraName && !skipsPolicy(r) {
			list = append(list, r)
		}
	}
	return list
}

func TestPublicHostHydraPaths(t *testing.T) {
	for name, o := range map[string]Options{
		"기본 값":                    {},
		"주소별 요청 제한을 켠 값":          {LimitAddresses: true},
		"ClientIDMetadata를 켠 값":   {ClientIDMetadata: true},
		"둘을 함께 켠 값":               {LimitAddresses: true, ClientIDMetadata: true},
		"출처 확인 헤더와 CORS 출처를 정한 값": {OriginHeader: "x-origin-verify", CORSOrigins: []string{"https://app.example.com"}},
	} {
		host := PublicHost(o, nil)
		t.Run(name+"은 응답이나 요청을 고치는 경로만 policy 서비스를 거쳐, 나머지 정한 경로는 거치지 않고 Hydra로 전달한다", func(t *testing.T) {
			for path, checked := range map[string]bool{
				"/oauth2/auth":                            true,
				"/.well-known/openid-configuration":       true,
				"/.well-known/oauth-authorization-server": true,
				"/oauth2/token":                           o.ClientIDMetadata,
				"/oauth2/revoke":                          false,
				"/oauth2/sessions/logout":                 false,
				"/oauth2/fallbacks/error":                 false,
				"/userinfo":                               false,
				"/.well-known/jwks.json":                  false,
			} {
				for _, p := range []string{path, path + "/"} {
					r := routeOf(t, host, p)
					require.Equal(t, cluster.HydraName, r.GetRoute().GetCluster(), p)
					require.Equal(t, checked, !skipsPolicy(r), p)
				}
			}
		})
		t.Run(name+"은 정하지 않은 경로에 policy 서비스를 거치지 않고 404로 응답한다", func(t *testing.T) {
			for _, path := range []string{"/", "//", "/x", "/oauth2/device/auth", "/oauth2/device/verify", "/oauth2/fallbacks/device",
				"/oauth2/fallbacks/login", "/oauth2/register", "/oauth2/register/x", "/credentials", "/version", "/oauth2/revoke//",
				"/userinfo/x", "/x/userinfo", "/USERINFO", "/.well-known/jwksxjson", "/health/ready/", "/identity", "/consents"} {
				r := routeOf(t, host, path)
				require.Equal(t, uint32(http.StatusNotFound), r.GetDirectResponse().GetStatus(), path)
				require.True(t, skipsPolicy(r), path)
			}
		})
	}
}
