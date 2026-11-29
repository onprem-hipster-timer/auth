// Package policy는 Envoy가 ext_proc로 묻는 Kratos 공개 API 요청 검사다. Hydra로 가는 요청(layout.ToHydra)은 보지 않고 넘긴다.
//
//   - 요청 헤더: forwardedHeaders 밖의 헤더(Cookie 포함)는 지우고 넘긴다
//   - 쿼리 문자열: 셀프서비스 제출 경로의 쿼리 문자열에 flow 밖의 키가 있으면 넘기지 않고 400 invalid_request_body로 답한다(queryRefused)
//   - 소셜 로그인 제출: GET 밖의 가입·로그인 제출 본문에서 traits.email을 빼고 넘긴다. 본문을 읽을 수 없으면 400 invalid_request_body(withoutOIDCEmail)
//   - 메일 제출: 메일을 큐에 넣는 POST에 Kratos가 200이나 303으로 답하면 응답을 내보내기 전에 Courier.Start를 부른다.
//     실패는 로그로만 남기고 응답은 그대로 내보낸다
//
// Envoy는 요청 헤더만 보내도록 설정돼 있다. 본문과 응답 헤더는 요청 헤더에 답하면서 필요한 요청에만 켠다(mode_override).
package policy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"strconv"
	"strings"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"

	"github.com/onprem-hipster-timer/auth/internal/layout"
)

// Courier는 메일을 보내는 courier 잡의 실행을 요청한다
type Courier interface {
	Start(ctx context.Context) error
}

// 성공하면 메일을 큐에 넣을 수 있는 제출 경로 (가입, 인증·복구 코드 요청, 설정 변경). 경로는 대소문자까지 같아야 한다
var mailFlowSubmitPaths = map[string]bool{
	layout.RegistrationSubmitPath: true,
	layout.VerificationSubmitPath: true,
	layout.RecoverySubmitPath:     true,
	layout.SettingsSubmitPath:     true,
}

// Server는 ext_proc 서버다
type Server struct {
	extprocv3.UnimplementedExternalProcessorServer
	Courier Courier
}

// Process는 HTTP 요청 하나의 ext_proc 스트림을 처리한다
func (s *Server) Process(stream extprocv3.ExternalProcessor_ProcessServer) error {
	var contentType string
	var startsCourier bool
	for {
		req, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		var resp *extprocv3.ProcessingResponse
		switch r := req.Request.(type) {
		case *extprocv3.ProcessingRequest_RequestHeaders:
			headers := r.RequestHeaders.GetHeaders()
			method, path := header(headers, ":method"), header(headers, ":path")
			if layout.ToHydra(path) {
				resp = &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_RequestHeaders{
					RequestHeaders: &extprocv3.HeadersResponse{},
				}}
				break
			}
			contentType = header(headers, "content-type")
			startsCourier = method == "POST" && mailFlowSubmitPaths[strings.SplitN(path, "?", 2)[0]]
			resp = onRequestHeaders(method, path, contentType, r.RequestHeaders.GetEndOfStream(), startsCourier)
			if continued := resp.GetRequestHeaders(); continued != nil {
				continued.Response = &extprocv3.CommonResponse{HeaderMutation: &extprocv3.HeaderMutation{
					RemoveHeaders: removedHeaders(headers),
				}}
			}
		case *extprocv3.ProcessingRequest_RequestBody:
			resp = onRequestBody(contentType, r.RequestBody.GetBody())
		case *extprocv3.ProcessingRequest_ResponseHeaders:
			if startsCourier && courierStatus(header(r.ResponseHeaders.GetHeaders(), ":status")) {
				if err := s.Courier.Start(stream.Context()); err != nil {
					log.Printf("courier 잡 실행 요청 실패: %v", err)
				}
			}
			resp = &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_ResponseHeaders{
				ResponseHeaders: &extprocv3.HeadersResponse{},
			}}
		default:
			return fmt.Errorf("처리하지 않는 메시지: %T", r)
		}
		if resp.GetImmediateResponse() != nil {
			// 거절한 요청은 Kratos에 닿지 않았다
			startsCourier = false
		}
		if err := stream.Send(resp); err != nil {
			return err
		}
	}
}

func onRequestHeaders(method, path, contentType string, endOfStream, startsCourier bool) *extprocv3.ProcessingResponse {
	if queryRefused(method, path) {
		return unreadableBody()
	}
	mode := &extprocconfigv3.ProcessingMode{}
	if method != "GET" && oidcSubmitPaths[submitPath(strings.SplitN(path, "?", 2)[0])] {
		if endOfStream {
			// 본문이 없는 제출은 빈 본문으로 본다
			if _, ok := withoutOIDCEmail(contentType, nil); !ok {
				return unreadableBody()
			}
		} else {
			mode.RequestBodyMode = extprocconfigv3.ProcessingMode_BUFFERED
		}
	}
	if startsCourier {
		mode.ResponseHeaderMode = extprocconfigv3.ProcessingMode_SEND
	}
	return &extprocv3.ProcessingResponse{
		Response:     &extprocv3.ProcessingResponse_RequestHeaders{RequestHeaders: &extprocv3.HeadersResponse{}},
		ModeOverride: mode,
	}
}

func onRequestBody(contentType string, body []byte) *extprocv3.ProcessingResponse {
	cleaned, ok := withoutOIDCEmail(contentType, body)
	if !ok {
		return unreadableBody()
	}
	common := &extprocv3.CommonResponse{}
	if !bytes.Equal(cleaned, body) {
		// Envoy는 Content-Length가 바꾼 본문의 길이와 다르면 넘기지 않는다
		common.HeaderMutation = &extprocv3.HeaderMutation{SetHeaders: []*corev3.HeaderValueOption{{
			Header: &corev3.HeaderValue{Key: "content-length", RawValue: []byte(strconv.Itoa(len(cleaned)))},
		}}}
		common.BodyMutation = &extprocv3.BodyMutation{Mutation: &extprocv3.BodyMutation_Body{Body: cleaned}}
	}
	return &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_RequestBody{
		RequestBody: &extprocv3.BodyResponse{Response: common},
	}}
}

func courierStatus(status string) bool {
	code, _ := strconv.Atoi(status)
	return code == 200 || code == 303
}

// header는 이름이 같은 첫 헤더 값이다. Envoy는 값을 raw_value에 담는다
func header(headers *corev3.HeaderMap, name string) string {
	for _, h := range headers.GetHeaders() {
		if h.GetKey() == name {
			if raw := h.GetRawValue(); raw != nil {
				return string(raw)
			}
			return h.GetValue()
		}
	}
	return ""
}

const unreadableBodyJSON = `{"error":{"id":"invalid_request_body","code":400,"status":"Bad Request","reason":"요청 본문을 읽을 수 없습니다."}}`

func unreadableBody() *extprocv3.ProcessingResponse {
	return &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_ImmediateResponse{
		ImmediateResponse: &extprocv3.ImmediateResponse{
			Status: &typev3.HttpStatus{Code: typev3.StatusCode_BadRequest},
			Headers: &extprocv3.HeaderMutation{SetHeaders: []*corev3.HeaderValueOption{{
				Header: &corev3.HeaderValue{Key: "content-type", RawValue: []byte("application/json")},
			}}},
			Body: []byte(unreadableBodyJSON),
		},
	}}
}
