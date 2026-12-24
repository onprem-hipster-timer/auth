package route

import (
	"net/url"

	routev3 "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/cluster"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/httpfilter"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// DoH는 DNS over HTTPS 리스너의 경로 설정이다. layout.DoHResolverPath의 요청을 resolver에, layout.DoHNewDomainResolverPath의 요청을
// newDomainResolver에 전달하고, 비어 있는 주소의 경로는 두지 않는다. 그 밖의 요청에는 Envoy가 404로 응답한다. 요청한 쪽이 다른 주소로 다시
// 요청하지 않도록 응답의 Location 헤더를 지운다.
func DoH(resolver, newDomainResolver string) *routev3.RouteConfiguration {
	host := &routev3.VirtualHost{
		Name: cluster.DoHName, Domains: []string{"*"},
		RequestHeadersToRemove: []string{"x-forwarded-proto"}, ResponseHeadersToRemove: []string{"location"},
	}
	if resolver != "" {
		host.Routes = append(host.Routes, dohRoute(layout.DoHResolverPath, resolver))
	}
	if newDomainResolver != "" {
		host.Routes = append(host.Routes, dohRoute(layout.DoHNewDomainResolverPath, newDomainResolver))
	}
	return &routev3.RouteConfiguration{Name: cluster.DoHName, VirtualHosts: []*routev3.VirtualHost{host}}
}

// dohRoute는 경로가 path인 요청을 resolver의 호스트에 그 주소의 경로와 쿼리로 전달하는 경로다. resolver는 clientconfig.FromEnv가 확인한
// https 주소다.
func dohRoute(path, resolver string) *routev3.Route {
	target, _ := url.Parse(resolver)
	return &routev3.Route{
		Match: &routev3.RouteMatch{PathSpecifier: &routev3.RouteMatch_Path{Path: path}},
		Action: &routev3.Route_Route{Route: &routev3.RouteAction{
			ClusterSpecifier: &routev3.RouteAction_Cluster{Cluster: cluster.DoHName},
			PrefixRewrite:    target.RequestURI(),
			Timeout:          durationpb.New(layout.DoHTimeout),
		}},
		TypedPerFilterConfig: map[string]*anypb.Any{httpfilter.DoHHostName: httpfilter.DoHHostRoute(target.Host)},
	}
}
