package httpfilter

import (
	rbacconfigv3 "github.com/envoyproxy/go-control-plane/envoy/config/rbac/v3"
	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	rbacv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/rbac/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
)

// Origin은 name 헤더의 값이 value와 정확히 같은 요청만 다음 필터로 전달하고, 그 밖의 요청에는 403으로 응답하는 RBAC
// 필터다.
func Origin(name, value string) *hcmv3.HttpFilter {
	return typedconfig.Filter("origin", &rbacv3.RBAC{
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
