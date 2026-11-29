// Package policy는 Envoy가 ext_proc로 묻는 Kratos 공개 API 요청 검사다. layout.IdentityPrefix 밖의 요청(Hydra로 간다)은
// 보지 않고 넘긴다. 규칙은 접두사를 뗀 Kratos 쪽 경로로 본다(Envoy는 policy 서비스에 물은 뒤에 접두사를 뗀다).
//
//   - 요청 헤더: ForwardHeaders에 없는 ClientAddressHeaders는 제거하고 전달한다. Cookie와 설정 변경의 Authorization은 Envoy가
//     제거한다(cmd/envoyconfig)
//   - 제출 검사(check): CheckSteps의 순서로 보고 처음 걸린 단계의 응답으로 답한다. 소셜 로그인 제출은 traits.email을 뺀 본문으로 넘긴다
//   - 메일 제출: 메일을 큐에 넣는 POST에 Kratos가 200이나 303으로 답하면 응답을 내보내기 전에 Courier.Start를 부른다.
//     실패는 로그로만 남기고 응답은 그대로 내보낸다
//   - 접근 기록: 로그인·가입 POST에 Kratos가 200으로 답하면 응답 본문의 identity id와 클라이언트 IP로 JSON 한 줄을 남긴다.
//     응답은 바꾸지 않는다(recordAccess)
//
// Envoy는 요청 헤더만 보내도록 설정돼 있다. 본문과 응답 헤더는 요청 헤더에 답하면서 필요한 요청에만 켠다(mode_override).
// 본문을 읽는 요청은 본문이 다 온 뒤에 검사한다.
package policy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/onprem-hipster-timer/auth/internal/layout"
)

// Courier는 메일 제출이 성공했을 때 응답을 내보내기 전에 부른다(MailSubmitHook).
type Courier interface {
	Start(ctx context.Context) error
}

// 성공하면 메일을 큐에 넣을 수 있는 제출 경로 (가입, 인증·복구 코드 요청, 설정 변경). 경로는 대소문자까지 같아야 한다.
var mailFlowSubmitPaths = map[string]bool{
	layout.RegistrationSubmitPath: true,
	layout.VerificationSubmitPath: true,
	layout.RecoverySubmitPath:     true,
	layout.SettingsSubmitPath:     true,
}

// Server는 ext_proc 서버다.
type Server struct {
	extprocv3.UnimplementedExternalProcessorServer
	Courier Courier
	// Limiter가 nil이면 제출을 세지 않는다
	Limiter *SubmitLimiter
	// Sessions는 설정 제출의 세션을 찾는다
	Sessions *SessionLookup
	// Guest가 nil이면 게스트 규칙이 꺼져 있다
	Guest *Guest
	// AccessLog는 접근 기록을 쓰는 곳이다. nil이면 표준 출력이다
	AccessLog io.Writer
	// ClientIPHeader는 클라이언트 주소를 담은 요청 헤더의 소문자 이름이다(ParseClientIPHeader). 비어 있으면 연결한 쪽 주소를 쓴다
	ClientIPHeader string
	// ForwardHeaders는 ClientAddressHeaders 중 Kratos로 전달하는 헤더의 소문자 이름이다(ParseForwardHeaders)
	ForwardHeaders map[string]bool
}

// request는 ext_proc 스트림 하나가 받은 Kratos 요청이다.
type request struct {
	method, path, contentType string
	submitPath                string // 쿼리 문자열을 뗀 경로의 검사 경로(submitPath)
	clientIP                  string
	identityID                string // 설정 제출 세션의 identity id (없으면 빈 값)
	sessionToken              string // X-Session-Token
	turnstileToken            string // X-Turnstile-Token
	guest                     bool   // 게스트 handle 로그인이나 게스트 세션의 설정 제출(Turnstile을 확인한다)
	accessEvent               string // Kratos가 200으로 답하면 남길 접근 기록의 이벤트 (없으면 빈 값)
	status                    string // Kratos 응답 상태
	startsCourier             bool
}

// settingsSubmit은 GET 밖의 설정 제출인지 답한다.
func (r *request) settingsSubmit() bool {
	return r.method != http.MethodGet && r.submitPath == layout.SettingsSubmitPath
}

// readsBody는 본문을 다 받은 뒤에 검사할 요청인지 답한다.
func (r *request) readsBody() bool {
	return r.method != http.MethodGet && inspectedSubmitPaths[r.submitPath]
}

// Process는 HTTP 요청 하나의 ext_proc 스트림을 처리한다.
func (s *Server) Process(stream extprocv3.ExternalProcessor_ProcessServer) error {
	var r request
	for {
		req, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		resp, err := s.respond(stream.Context(), &r, req)
		if err != nil {
			return err
		}
		if resp.GetImmediateResponse() != nil {
			// 거절한 요청은 Kratos에 닿지 않았다
			r.startsCourier = false
		}
		if err := stream.Send(resp); err != nil {
			return err
		}
	}
}

// respond는 스트림의 메시지 하나에 답한다. r은 스트림이 받은 Kratos 요청이다.
func (s *Server) respond(
	ctx context.Context, r *request, req *extprocv3.ProcessingRequest,
) (*extprocv3.ProcessingResponse, error) {
	switch m := req.Request.(type) {
	case *extprocv3.ProcessingRequest_RequestHeaders:
		return s.onRequestHeadersMessage(ctx, r, m.RequestHeaders, req.GetAttributes()), nil
	case *extprocv3.ProcessingRequest_RequestBody:
		return s.onRequestBody(ctx, r, m.RequestBody.GetBody()), nil
	case *extprocv3.ProcessingRequest_ResponseHeaders:
		return s.onResponseHeaders(ctx, r, m.ResponseHeaders.GetHeaders()), nil
	case *extprocv3.ProcessingRequest_ResponseBody:
		return s.onResponseBody(r, m.ResponseBody), nil
	default:
		return nil, fmt.Errorf("처리하지 않는 메시지: %T", m)
	}
}

// onRequestHeadersMessage는 요청 헤더로 r을 채워 검사한다. Kratos로 가지 않는 요청은 r을 채우지 않고 그대로 넘긴다.
func (s *Server) onRequestHeadersMessage(
	ctx context.Context, r *request, msg *extprocv3.HttpHeaders, attributes map[string]*structpb.Struct,
) *extprocv3.ProcessingResponse {
	headers := msg.GetHeaders()
	method := header(headers, ":method")
	path, toKratos := layout.KratosPath(header(headers, ":path"))
	if !toKratos {
		return &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_RequestHeaders{
			RequestHeaders: &extprocv3.HeadersResponse{},
		}}
	}
	pathOnly := strings.SplitN(path, "?", 2)[0]
	*r = request{
		method:         method,
		path:           path,
		contentType:    header(headers, contentTypeHeader),
		submitPath:     submitPath(pathOnly),
		clientIP:       clientIP(headers, attributes, s.ClientIPHeader),
		sessionToken:   header(headers, "x-session-token"),
		turnstileToken: header(headers, turnstileTokenHeader),
		startsCourier:  method == http.MethodPost && mailFlowSubmitPaths[pathOnly],
	}
	if method == http.MethodPost {
		r.accessEvent = accessEvents[r.submitPath]
	}
	resp := s.onRequestHeaders(ctx, r, msg.GetEndOfStream())
	if continued := resp.GetRequestHeaders(); continued != nil {
		continued.Response = &extprocv3.CommonResponse{HeaderMutation: &extprocv3.HeaderMutation{
			RemoveHeaders: removedHeaders(headers, s.ForwardHeaders),
		}}
	}
	return resp
}

// onResponseHeaders는 Kratos 응답 상태를 기억하고, 메일 제출이 성공했으면 Courier.Start를 부른다.
func (s *Server) onResponseHeaders(
	ctx context.Context, r *request, headers *corev3.HeaderMap,
) *extprocv3.ProcessingResponse {
	r.status = header(headers, ":status")
	if r.startsCourier && courierStatus(r.status) {
		if err := s.Courier.Start(ctx); err != nil {
			log.Printf("메일 제출 훅 요청 실패: %v", err)
		}
	}
	return &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_ResponseHeaders{
		ResponseHeaders: &extprocv3.HeadersResponse{},
	}}
}

// onResponseBody는 Kratos가 200으로 답한 로그인·가입 응답 본문을 다 받으면 접근 기록을 남긴다.
func (s *Server) onResponseBody(r *request, body *extprocv3.HttpBody) *extprocv3.ProcessingResponse {
	if r.accessEvent != "" && r.status == "200" && body.GetEndOfStream() {
		s.recordAccess(r, body.GetBody())
	}
	return &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_ResponseBody{
		ResponseBody: &extprocv3.BodyResponse{},
	}}
}

func (s *Server) onRequestHeaders(ctx context.Context, r *request, endOfStream bool) *extprocv3.ProcessingResponse {
	mode := &extprocconfigv3.ProcessingMode{}
	if r.readsBody() && !endOfStream {
		mode.RequestBodyMode = extprocconfigv3.ProcessingMode_BUFFERED
	} else if refusal, _ := s.check(ctx, r, nil); refusal != nil {
		// 본문이 없는 제출은 빈 본문으로 본다
		return refusal
	}
	if r.startsCourier || r.accessEvent != "" {
		mode.ResponseHeaderMode = extprocconfigv3.ProcessingMode_SEND
	}
	if r.accessEvent != "" {
		// 본문은 Envoy의 버퍼 한도까지만 모아 받는다. 한도를 넘는 응답은 나머지를 policy를 거치지 않고 내보낸다
		mode.ResponseBodyMode = extprocconfigv3.ProcessingMode_BUFFERED_PARTIAL
	}
	return &extprocv3.ProcessingResponse{
		Response:     &extprocv3.ProcessingResponse_RequestHeaders{RequestHeaders: &extprocv3.HeadersResponse{}},
		ModeOverride: mode,
	}
}

func (s *Server) onRequestBody(ctx context.Context, r *request, body []byte) *extprocv3.ProcessingResponse {
	refusal, cleaned := s.check(ctx, r, body)
	if refusal != nil {
		return refusal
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

// recordAccess는 Kratos가 200으로 답한 로그인·가입 응답 본문의 identity id로 접근 기록을 남긴다. 응답은 바꾸지 않는다.
func (s *Server) recordAccess(r *request, body []byte) {
	identityID := responseIdentityID(body)
	if identityID == "" {
		return
	}
	w := s.AccessLog
	if w == nil {
		w = os.Stdout
	}
	if err := writeAccessRecord(w, r.accessEvent, identityID, r.clientIP, time.Now()); err != nil {
		log.Printf("접근 기록 실패: %v", err)
	}
}

func courierStatus(status string) bool {
	code, _ := strconv.Atoi(status)
	return code == 200 || code == 303
}

// header는 이름이 같은 첫 헤더 값이다. Envoy는 값을 raw_value에 담는다.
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

const unreadableBodyJSON = `{"error":{"id":"invalid_request_body","code":400,"status":"Bad Request",` +
	`"reason":"요청 본문을 읽을 수 없습니다."}}`

// errorResponse는 Kratos로 넘기지 않고 resp의 상태와 JSON 본문으로 바로 답한다.
func errorResponse(resp Response) *extprocv3.ProcessingResponse {
	return &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_ImmediateResponse{
		ImmediateResponse: &extprocv3.ImmediateResponse{
			Status: &typev3.HttpStatus{Code: resp.Status},
			Headers: &extprocv3.HeaderMutation{SetHeaders: []*corev3.HeaderValueOption{{
				Header: &corev3.HeaderValue{Key: contentTypeHeader, RawValue: []byte(jsonMediaType)},
			}}},
			Body: []byte(resp.Body),
		},
	}}
}
