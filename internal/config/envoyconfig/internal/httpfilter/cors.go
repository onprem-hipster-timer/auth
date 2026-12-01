package httpfilter

import (
	"strings"

	corsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/cors/v3"
	hcmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig/internal/typedconfig"
)

// CORSName은 CORS 필터의 이름이다. 경로 설정(CORSPolicy)이 이 이름으로 붙는다.
const CORSName = "envoy.filters.http.cors"

// CORS 응답이 허용하는 메서드와 요청 헤더, 클라이언트에 공개하는 응답 헤더. 웹 클라이언트가 Kratos와 Hydra에 보내는 요청의
// 메서드와 헤더다.
var (
	corsAllowMethods  = []string{"GET", "POST", "DELETE"}
	corsAllowHeaders  = []string{"content-type", "accept", "authorization", "x-session-token", "x-turnstile-token"}
	corsExposeHeaders = []string{"retry-after"}
)

// CORS는 경로 설정(CORSPolicy)에 따라 교차 출처 요청에 답하는 필터다.
func CORS() *hcmv3.HttpFilter {
	return typedconfig.Filter(CORSName, &corsv3.Cors{})
}

// CORSPolicy는 origins의 출처만 허용하는 경로 설정이다. 허용한 출처의 사전 요청(preflight)은 Envoy가 직접 응답하고, 허용하지 않은
// 출처의 사전 요청도 전달하지 않는다. 허용한 출처의 자격 증명(쿠키)을 포함한 요청을 허용한다.
func CORSPolicy(origins []string) *anypb.Any {
	var match []*matcherv3.StringMatcher
	for _, o := range origins {
		match = append(match, &matcherv3.StringMatcher{MatchPattern: &matcherv3.StringMatcher_Exact{Exact: o}})
	}
	return typedconfig.Any(&corsv3.CorsPolicy{
		AllowOriginStringMatch:       match,
		AllowMethods:                 strings.Join(corsAllowMethods, ", "),
		AllowHeaders:                 strings.Join(corsAllowHeaders, ", "),
		ExposeHeaders:                strings.Join(corsExposeHeaders, ", "),
		AllowCredentials:             wrapperspb.Bool(true),
		ForwardNotMatchingPreflights: wrapperspb.Bool(false),
	})
}
