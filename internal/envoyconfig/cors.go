package envoyconfig

import (
	"strings"

	corsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/cors/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

const corsFilter = "envoy.filters.http.cors"

// CORS 응답이 허용하는 메서드와 요청 헤더, 클라이언트에 공개하는 응답 헤더. 웹 클라이언트가 Kratos와 Hydra에 보내는 요청의
// 메서드와 헤더다.
var (
	CORSAllowMethods  = []string{"GET", "POST", "DELETE"}
	CORSAllowHeaders  = []string{"content-type", "accept", "authorization", "x-session-token", "x-turnstile-token"}
	CORSExposeHeaders = []string{"retry-after"}
)

// corsPolicy는 origins의 출처만 허용하는 CORS 설정이다. 허용한 출처의 사전 요청(preflight)은 Envoy가 직접 응답하고, 허용하지 않은
// 출처의 사전 요청도 전달하지 않는다. 허용한 출처의 자격 증명(쿠키)을 포함한 요청을 허용한다.
func corsPolicy(origins []string) *corsv3.CorsPolicy {
	var match []*matcherv3.StringMatcher
	for _, o := range origins {
		match = append(match, &matcherv3.StringMatcher{MatchPattern: &matcherv3.StringMatcher_Exact{Exact: o}})
	}
	return &corsv3.CorsPolicy{
		AllowOriginStringMatch:       match,
		AllowMethods:                 strings.Join(CORSAllowMethods, ", "),
		AllowHeaders:                 strings.Join(CORSAllowHeaders, ", "),
		ExposeHeaders:                strings.Join(CORSExposeHeaders, ", "),
		AllowCredentials:             wrapperspb.Bool(true),
		ForwardNotMatchingPreflights: wrapperspb.Bool(false),
	}
}
