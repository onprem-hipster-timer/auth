package extproctest

import (
	"strings"
	"testing"

	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"
)

// submitBody는 요청 헤더를 보내 본문을 모아 받게 한 뒤 본문을 보내고 그 답을 돌려준다.
func submitBody(t *testing.T, stream extprocv3.ExternalProcessor_ProcessClient, method, path, contentType, body string) *extprocv3.ProcessingResponse {
	t.Helper()
	resp := exchange(t, stream, requestHeaders(method, path, contentType, false))
	require.Equal(t, extprocconfigv3.ProcessingMode_BUFFERED, resp.GetModeOverride().GetRequestBodyMode(), "본문을 모아 받지 않음: %v", resp)
	return exchange(t, stream, requestBody(body))
}

// validForm은 제출 경로 path(대소문자 구분 없이)에 넘기는 폼 본문이다.
func validForm(path string) string {
	lower := strings.ToLower(path)
	switch {
	case strings.Contains(lower, "/registration"):
		return "method=password&password=x&traits.email=a%40example.com"
	case strings.Contains(lower, "/verification"), strings.Contains(lower, "/recovery"):
		return "method=code&email=a%40example.com"
	}
	return "identifier=a%40example.com&method=password&password=x"
}

// submitForm은 ip가 path에 method로 폼 본문 validForm(path)을 보내고 요청 헤더 단계의 답을 돌려준다. 본문 단계에서 넘기지
// 않으면 실패한다.
func submitForm(t *testing.T, stream extprocv3.ExternalProcessor_ProcessClient, method, path, ip string) *extprocv3.ProcessingResponse {
	t.Helper()
	resp := exchange(t, stream, fromIP(method, path, formType, ip, false))
	require.NotNil(t, resp.GetRequestHeaders(), "넘기지 않음: %v", resp)
	body := exchange(t, stream, requestBody(validForm(path)))
	require.NotNil(t, body.GetRequestBody(), "본문을 넘기지 않음: %v", body)
	return resp
}

// submitWith는 extra 헤더(이름, 값 쌍)를 붙여 203.0.113.1에서 제출 하나를 보내고 그 답을 돌려준다.
func submitWith(t *testing.T, stream extprocv3.ExternalProcessor_ProcessClient, method, path, contentType, body string, extra ...string) *extprocv3.ProcessingResponse {
	t.Helper()
	pairs := append([]string{":method", method, ":path", path, "content-type", contentType, "x-forwarded-for", "203.0.113.1"}, extra...)
	resp := exchange(t, stream, &extprocv3.ProcessingRequest{
		Request:    &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{Headers: headerMap(pairs...)}},
		Attributes: sourceAddress("127.0.0.1:40000"),
	})
	if resp.GetRequestHeaders() == nil {
		return resp
	}
	return exchange(t, stream, requestBody(body))
}
