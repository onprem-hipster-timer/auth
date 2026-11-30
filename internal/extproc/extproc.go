package extproc

import (
	"strconv"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"

	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// headerValue는 key 헤더를 value로 설정하는 값이다. Envoy는 값을 raw_value로 읽는다.
func headerValue(key, value string) *corev3.HeaderValueOption {
	return &corev3.HeaderValueOption{Header: &corev3.HeaderValue{Key: key, RawValue: []byte(value)}}
}

// immediate는 요청을 전달하지 않고 status, headers, body로 바로 응답하는 메시지다.
func immediate(
	status typev3.StatusCode, body string, headers ...*corev3.HeaderValueOption,
) *extprocv3.ProcessingResponse {
	return &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_ImmediateResponse{
		ImmediateResponse: &extprocv3.ImmediateResponse{
			Status:  &typev3.HttpStatus{Code: status},
			Headers: &extprocv3.HeaderMutation{SetHeaders: headers},
			Body:    []byte(body),
		},
	}}
}

// refusalResponse는 요청을 Kratos로 전달하지 않고 refusal의 상태, 헤더, 본문으로 바로 응답하는 메시지다.
func refusalResponse(refusal *policy.Refusal) *extprocv3.ProcessingResponse {
	headers := make([]*corev3.HeaderValueOption, 0, len(refusal.Headers))
	for _, h := range refusal.Headers {
		headers = append(headers, headerValue(h.Name, h.Value))
	}
	return immediate(typev3.StatusCode(refusal.Status), refusal.Body, headers...)
}

// continueRequestHeaders는 요청 헤더에 common을 적용하고 mode로 다음 단계를 설정해 계속 진행하는 메시지다.
func continueRequestHeaders(
	common *extprocv3.CommonResponse, mode *extprocconfigv3.ProcessingMode,
) *extprocv3.ProcessingResponse {
	return &extprocv3.ProcessingResponse{
		Response: &extprocv3.ProcessingResponse_RequestHeaders{
			RequestHeaders: &extprocv3.HeadersResponse{Response: common},
		},
		ModeOverride: mode,
	}
}

// continueRequestBody는 요청 본문에 common을 적용하고 계속 진행하는 메시지다.
func continueRequestBody(common *extprocv3.CommonResponse) *extprocv3.ProcessingResponse {
	return &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_RequestBody{
		RequestBody: &extprocv3.BodyResponse{Response: common},
	}}
}

// continueResponseHeaders는 응답 헤더를 바꾸지 않고 계속 진행하는 메시지다.
func continueResponseHeaders() *extprocv3.ProcessingResponse {
	return &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_ResponseHeaders{
		ResponseHeaders: &extprocv3.HeadersResponse{},
	}}
}

// continueResponseBody는 응답 본문을 바꾸지 않고 계속 진행하는 메시지다.
func continueResponseBody() *extprocv3.ProcessingResponse {
	return &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_ResponseBody{
		ResponseBody: &extprocv3.BodyResponse{},
	}}
}

// replacingBody는 본문을 body로 바꾸고 Content-Length를 그 길이로 설정하는 변경이다. Envoy는 Content-Length가 바꾼 본문의
// 길이와 다르면 전달하지 않는다.
func replacingBody(body []byte) *extprocv3.CommonResponse {
	return &extprocv3.CommonResponse{
		HeaderMutation: &extprocv3.HeaderMutation{SetHeaders: []*corev3.HeaderValueOption{
			headerValue("content-length", strconv.Itoa(len(body))),
		}},
		BodyMutation: &extprocv3.BodyMutation{Mutation: &extprocv3.BodyMutation_Body{Body: body}},
	}
}
