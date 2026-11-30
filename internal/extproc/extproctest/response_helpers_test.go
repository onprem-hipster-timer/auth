package extproctest

import (
	"encoding/json/v2"
	"net/http"
	"testing"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// assertResponse는 resp가 want의 상태와 본문, Content-Type: application/json으로 바로 응답하는지 검사한다.
func assertResponse(t *testing.T, resp *extprocv3.ProcessingResponse, want policy.Response) {
	t.Helper()
	immediate := resp.GetImmediateResponse()
	require.Equal(t, want.Status, int(immediate.GetStatus().GetCode()), "응답 %v", resp)
	require.Equal(t, want.Body, string(immediate.GetBody()), "응답 %v", resp)
	set := immediate.GetHeaders().GetSetHeaders()
	require.Len(t, set, 1, "헤더 %v", set)
	require.Equal(t, "content-type", set[0].GetHeader().GetKey())
	require.Equal(t, "application/json", string(set[0].GetHeader().GetRawValue()))
}

// 본문 형식 단계가 답하는 응답.
var (
	unreadableBody = policy.Response{Status: http.StatusBadRequest, Body: `{"error":{"id":"invalid_request_body","code":400,` +
		`"status":"Bad Request","reason":"요청 본문을 읽을 수 없습니다."}}`}
	invalidMethod = policy.Response{Status: http.StatusBadRequest, Body: `{"error":{"id":"invalid_method","code":400,` +
		`"status":"Bad Request","reason":"method가 없거나 이 요청에 쓸 수 없는 값입니다."}}`}
)

// undefinedField는 필드 name을 적은 400 undefined_field 응답이다. name은 JSON 문자열 안에서 이스케이프가 필요 없는 이름이다.
func undefinedField(name string) policy.Response {
	return policy.Response{Status: http.StatusBadRequest, Body: `{"error":{"id":"undefined_field","code":400,` +
		`"status":"Bad Request","reason":"method가 받지 않는 필드입니다: ` + name + `"}}`}
}

// invalidFieldType은 필드 name과 받는 형식 want를 적은 400 invalid_field_type 응답이다.
func invalidFieldType(name, want string) policy.Response {
	return policy.Response{Status: http.StatusBadRequest, Body: `{"error":{"id":"invalid_field_type","code":400,` +
		`"status":"Bad Request","reason":"필드의 값 형식이 맞지 않습니다: ` + name + `(` + want + `)"}}`}
}

func assertUnreadableBody(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	assertResponse(t, resp, unreadableBody)
}

func assertInvalidMethod(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	assertResponse(t, resp, invalidMethod)
}

func assertInvalidIdentifier(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	assertResponse(t, resp, policy.Response{Status: http.StatusBadRequest, Body: `{"error":{"id":"invalid_identifier","code":400,` +
		`"status":"Bad Request","reason":"로그인 식별자와 이메일에는 ASCII 문자만 쓸 수 있습니다."}}`})
}

func headerValues(resp *extprocv3.ProcessingResponse) []*corev3.HeaderValue {
	var values []*corev3.HeaderValue
	for _, h := range resp.GetImmediateResponse().GetHeaders().GetSetHeaders() {
		values = append(values, h.GetHeader())
	}
	return values
}

// rateLimitLimit은 resp가 담은 x-ratelimit-limit 헤더 값이다.
func rateLimitLimit(resp *extprocv3.ProcessingResponse) string {
	for _, h := range headerValues(resp) {
		if h.GetKey() == "x-ratelimit-limit" {
			return string(h.GetRawValue())
		}
	}
	return ""
}

// jsonString은 s를 JSON 문자열로 쓴 것이다.
func jsonString(s string) string {
	out, _ := json.Marshal(s)
	return string(out)
}

func assertForwarded(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	require.NotNil(t, resp.GetRequestBody(), "넘기지 않음: %v", resp)
}
