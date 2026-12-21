package httpfilter

import (
	rbacconfigv3 "github.com/envoyproxy/go-control-plane/envoy/config/rbac/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	rbacv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/rbac/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	"google.golang.org/protobuf/types/known/anypb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
)

// OriginName은 Origin 필터의 이름이다.
const OriginName = "origin"

// Origin은 name 헤더의 값이 value와 정확히 같은 요청만 다음 필터로 전달하고, 그 밖의 요청에는 403으로 응답하는 RBAC
// 필터다.
func Origin(name, value string) *hcmv3.HttpFilter {
	return typedconfig.Filter(OriginName, &rbacv3.RBAC{
		Rules: &rbacconfigv3.RBAC{
			Action: rbacconfigv3.RBAC_ALLOW,
			Policies: map[string]*rbacconfigv3.Policy{
				"origin-header": {
					Permissions: []*rbacconfigv3.Permission{{Rule: &rbacconfigv3.Permission_Any{Any: true}}},
					Principals: []*rbacconfigv3.Principal{{Identifier: &rbacconfigv3.Principal_Header{Header: &routev3.HeaderMatcher{
						Name: name,
						HeaderMatchSpecifier: &routev3.HeaderMatcher_StringMatch{StringMatch: &matcherv3.StringMatcher{
							MatchPattern: &matcherv3.StringMatcher_Exact{Exact: value},
						}},
					}}}},
				},
			},
		},
	})
}

// OriginDisabled는 Origin 필터를 거치지 않는 경로 설정이다. 규칙(rbac)이 없는 RBACPerRoute는 그 경로에서 필터를 끈다.
func OriginDisabled() *anypb.Any {
	return typedconfig.Any(&rbacv3.RBACPerRoute{})
}
