package route

import (
	"net/http"

	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/cluster"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/httpfilter"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// AdminOperations는 layout.AdminOperations의 요청을 layout.IdentityPrefix를 떼어 Kratos 관리 API나 Hydra 관리 API로 전달하는
// 경로와, 그 밖의 layout.AdminPrefix 하위 요청(대소문자 구분 없음)에 404로 응답하는 경로다. perRoute는 각 경로의 필터별 설정이다.
func AdminOperations(perRoute map[string]*anypb.Any) []*routev3.Route {
	var list []*routev3.Route
	for _, op := range layout.AdminOperations {
		target := cluster.KratosAdminName
		if op.Hydra {
			target = cluster.HydraAdminName
		}
		r := route(&routev3.RouteMatch{
			PathSpecifier: &routev3.RouteMatch_Prefix{Prefix: layout.AdminPrefix},
			Headers: []*routev3.HeaderMatcher{
				exactHeader(":method", op.Method),
				regexHeader(":path", layout.AdminPathRegex(op)),
			},
		}, target)
		r.GetRoute().PrefixRewrite = "/admin/"
		// Hydra 관리 API로 가는 경로는 Hydra 공개 API 경로와 같이 Envoy의 기본 응답 시간을 쓴다
		if !op.Hydra {
			r.GetRoute().Timeout = durationpb.New(layout.KratosResponseTimeout)
		}
		r.TypedPerFilterConfig = perRoute
		list = append(list, r)
	}
	return append(list, AdminNotFound())
}

// AdminNotFound는 layout.AdminPrefix 하위 요청(대소문자 구분 없음)에 전달하지 않고 404로 응답하는 경로다.
func AdminNotFound() *routev3.Route {
	return &routev3.Route{
		Match: &routev3.RouteMatch{
			PathSpecifier: &routev3.RouteMatch_Prefix{Prefix: layout.AdminPrefix},
			CaseSensitive: wrapperspb.Bool(false),
		},
		Action: &routev3.Route_DirectResponse{DirectResponse: &routev3.DirectResponseAction{Status: http.StatusNotFound}},
		// 응답만 하므로 policy 서비스를 호출하지 않는다
		TypedPerFilterConfig: map[string]*anypb.Any{httpfilter.ExtProcName: httpfilter.ExtProcDisabled()},
	}
}
