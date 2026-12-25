package route

import (
	"net/http"
	"regexp"
	"testing"

	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/cluster"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/httpfilter"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func TestPublicHostExtProc(t *testing.T) {
	t.Run("인가 서비스 경로와 준비 상태 경로는 policy 서비스를 거치지 않는다", func(t *testing.T) {
		host := PublicHost(Options{}, nil)
		for path, name := range map[string]string{
			layout.ConsentPath: cluster.ConsentName, layout.LogoutPath: cluster.ConsentName, layout.ReadyPath: cluster.HydraName,
		} {
			r := routeOf(t, host, path)
			require.Equal(t, name, r.GetRoute().GetCluster(), path)
			require.True(t, skipsPolicy(r), path)
		}
	})
	t.Run("응답을 고치는 Hydra 경로는 인가 엔드포인트와 discovery 경로, 그 끝에 슬래시 하나를 붙인 경로만 받는다", func(t *testing.T) {
		regex := regexp.MustCompile("^(?:" + hydraRewrittenRoute(false).GetMatch().GetSafeRegex().GetRegex() + ")$")
		for _, path := range []string{"/oauth2/auth", "/oauth2/auth/", "/.well-known/openid-configuration",
			"/.well-known/openid-configuration/", "/.well-known/oauth-authorization-server", "/.well-known/oauth-authorization-server/"} {
			require.True(t, regex.MatchString(path), path)
		}
		for _, path := range []string{"/oauth2/auth//", "/OAUTH2/AUTH", "/oauth2/token", "/oauth2/authx", "/.well-known/jwks.json",
			"/.well-known/openid-configurationx", "/oauth2/sessions/logout"} {
			require.False(t, regex.MatchString(path), path)
		}
	})
}

func TestPublicHostClientIDMetadata(t *testing.T) {
	t.Run("ClientIDMetadata를 켜면 응답을 고치는 Hydra 경로가 토큰 엔드포인트와 그 끝에 슬래시 하나를 붙인 경로도 받는다", func(t *testing.T) {
		routes := rewritten(PublicHost(Options{ClientIDMetadata: true}, nil).GetRoutes())
		require.Len(t, routes, 1)
		regex := regexp.MustCompile("^(?:" + routes[0].GetMatch().GetSafeRegex().GetRegex() + ")$")
		for _, path := range []string{"/oauth2/token", "/oauth2/token/", "/oauth2/auth", "/.well-known/openid-configuration"} {
			require.True(t, regex.MatchString(path), path)
		}
		for _, path := range []string{"/oauth2/token//", "/OAUTH2/TOKEN", "/oauth2/tokenx", "/oauth2/revoke"} {
			require.False(t, regex.MatchString(path), path)
		}
	})
}

func TestPublicHostHeaders(t *testing.T) {
	t.Run("기본 값은 모든 경로에서 요청 헤더를 지우거나 넣지 않는다", func(t *testing.T) {
		host := PublicHost(Options{}, nil)
		require.Empty(t, host.GetRequestHeadersToRemove())
		require.Empty(t, host.GetRequestHeadersToAdd())
	})
	t.Run("출처 확인 헤더를 정한 값은 모든 경로에서 그 헤더만 지운다", func(t *testing.T) {
		host := PublicHost(Options{OriginHeader: "x-origin-verify"}, nil)
		require.Equal(t, []string{"x-origin-verify"}, host.GetRequestHeadersToRemove())
		require.Empty(t, host.GetRequestHeadersToAdd())
	})
}

func TestPublicHostAdminPrefix(t *testing.T) {
	for name, admin := range map[string][]*routev3.Route{"관리 경로가 없는 값": nil, "관리 경로가 있는 값": AdminOperations(nil)} {
		t.Run(name+"은 Kratos 경로보다 앞에서 관리 접두사 하위 요청에 대소문자 구분 없이 404로 응답한다", func(t *testing.T) {
			for _, r := range PublicHost(Options{}, admin).GetRoutes() {
				match := r.GetMatch()
				require.NotEqual(t, layout.IdentityPrefix, match.GetPrefix(), "Kratos 경로가 404 경로보다 앞에 있음")
				if match.GetPrefix() == layout.AdminPrefix && len(match.GetHeaders()) == 0 {
					require.NotNil(t, match.GetCaseSensitive(), "경로 %v", r)
					require.False(t, match.GetCaseSensitive().GetValue(), "경로 %v", r)
					require.Equal(t, uint32(http.StatusNotFound), r.GetDirectResponse().GetStatus(), "경로 %v", r)
					return
				}
			}
			require.Fail(t, "404 경로가 없음")
		})
	}
}

func TestPublicHostAddressLimit(t *testing.T) {
	limited := func(o Options) []*routev3.Route {
		var list []*routev3.Route
		for _, r := range PublicHost(o, AdminOperations(nil)).GetRoutes() {
			if r.GetMetadata() != nil {
				require.True(t, proto.Equal(httpfilter.AddressLimitRoute(), r.GetMetadata()), "경로 %v", r)
				list = append(list, r)
			}
		}
		return list
	}
	t.Run("주소별 요청 제한을 켜면 설정 변경 제출 경로와 policy 서비스가 검사하는 Kratos 경로에만 표시가 있다", func(t *testing.T) {
		got := limited(Options{LimitAddresses: true})
		require.Len(t, got, 2)
		require.True(t, proto.Equal(settingsSubmitRoute().GetMatch(), got[0].GetMatch()))
		require.True(t, proto.Equal(kratosRoute().GetMatch(), got[1].GetMatch()))
	})
	t.Run("주소별 요청 제한을 끄면 표시가 없다", func(t *testing.T) {
		require.Empty(t, limited(Options{}))
	})
	t.Run("ClientIDMetadata를 켜도 주소별 요청 제한을 끄면 표시가 없다", func(t *testing.T) {
		require.Empty(t, limited(Options{ClientIDMetadata: true}))
	})
	t.Run("ClientIDMetadata와 주소별 요청 제한을 함께 켜면 인가 엔드포인트에도 표시가 있다", func(t *testing.T) {
		got := limited(Options{LimitAddresses: true, ClientIDMetadata: true})
		require.Len(t, got, 3)
		auth := got[2]
		require.Equal(t, cluster.HydraName, auth.GetRoute().GetCluster())
		require.Nil(t, auth.GetTypedPerFilterConfig()[httpfilter.ExtProcName], "인가 엔드포인트는 policy 서비스를 거친다")
		regex := regexp.MustCompile("^(?:" + auth.GetMatch().GetSafeRegex().GetRegex() + ")$")
		for _, path := range []string{"/oauth2/auth", "/oauth2/auth/"} {
			require.True(t, regex.MatchString(path), path)
		}
		for _, path := range []string{"/oauth2/token", "/.well-known/openid-configuration", "/oauth2/auth//", "/OAUTH2/AUTH"} {
			require.False(t, regex.MatchString(path), path)
		}
	})
}

func TestPublicHostClientIDMetadataLimitedRoutes(t *testing.T) {
	t.Run("인가 엔드포인트를 떼어 내도 응답을 고치는 Hydra 경로가 받는 경로는 그대로다", func(t *testing.T) {
		var regexes []*regexp.Regexp
		for _, r := range rewritten(PublicHost(Options{LimitAddresses: true, ClientIDMetadata: true}, nil).GetRoutes()) {
			regexes = append(regexes, regexp.MustCompile("^(?:"+r.GetMatch().GetSafeRegex().GetRegex()+")$"))
		}
		require.Len(t, regexes, 2)
		matched := func(path string) int {
			n := 0
			for _, re := range regexes {
				if re.MatchString(path) {
					n++
				}
			}
			return n
		}
		for _, path := range []string{"/oauth2/auth", "/oauth2/auth/", "/oauth2/token", "/oauth2/token/",
			"/.well-known/openid-configuration", "/.well-known/oauth-authorization-server/"} {
			require.Equal(t, 1, matched(path), path)
		}
		for _, path := range []string{"/oauth2/revoke", "/oauth2/auth//", "/.well-known/jwks.json"} {
			require.Zero(t, matched(path), path)
		}
	})
}
