package policy

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
)

// whoamiPath는 Kratos의 세션 확인 경로다. 쿼리 문자열에 tokenizeParam이 있으면 Kratos가 세션을 JWT로 변환해 반환한다.
const (
	whoamiPath    = "/sessions/whoami"
	tokenizeParam = "tokenize_as"
)

// conversionFailedJSON은 토큰 변환 요청에 Kratos가 5xx로 응답했을 때 본문 대신 반환하는 본문이다. 상태 코드(%d)와
// 그 이름(%s)은 Kratos 응답의 값이다.
const conversionFailedJSON = `{"error":{"id":"tokenize_failed","code":%d,"status":"%s","reason":"API 토큰을 발급할 수 없습니다."}}`

// tokenizeRequest는 Kratos 경로 path(경로?쿼리 문자열)가 쿼리 문자열에 tokenize_as가 있는 whoami 요청인지 답한다.
// Kratos와 같이 url.ParseQuery로 읽을 수 있는 항목만 본다.
func tokenizeRequest(path string) bool {
	p, query, _ := strings.Cut(path, "?")
	if p != whoamiPath {
		return false
	}
	values, _ := url.ParseQuery(query)
	return values.Has(tokenizeParam)
}

// tokenizeFailed는 토큰 변환 요청의 5xx 응답의 본문을 conversionFailedJSON으로 바꾸는 메시지다. 상태 코드는 유지한다.
// 5xx가 아니면 nil이다(4xx 응답은 Kratos의 본문을 그대로 전달한다).
func tokenizeFailed(status string) *extprocv3.ProcessingResponse {
	code, _ := strconv.Atoi(status)
	if code < 500 {
		return nil
	}
	body := fmt.Sprintf(conversionFailedJSON, code, http.StatusText(code))
	// CONTINUE_AND_REPLACE는 Kratos의 본문을 받지 않고 버린다. Envoy가 Content-Length를 제거하고 chunked로 전송한다
	return &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_ResponseHeaders{
		ResponseHeaders: &extprocv3.HeadersResponse{Response: &extprocv3.CommonResponse{
			Status: extprocv3.CommonResponse_CONTINUE_AND_REPLACE,
			HeaderMutation: &extprocv3.HeaderMutation{
				SetHeaders: []*corev3.HeaderValueOption{headerValue(contentTypeHeader, jsonMediaType)},
			},
			BodyMutation: &extprocv3.BodyMutation{Mutation: &extprocv3.BodyMutation_Body{Body: []byte(body)}},
		}},
	}}
}
