// Package policy는 Envoy가 ext_proc로 묻는 Kratos 공개 API 요청 검사다. layout.IdentityPrefix 밖의 요청(Hydra로 간다)은
// 보지 않고 넘긴다. 규칙은 접두사를 뗀 Kratos 쪽 경로로 본다(Envoy는 policy 서비스에 물은 뒤에 접두사를 뗀다).
//
//   - 요청 헤더: forwardedHeaders 밖의 헤더(Cookie 포함)는 지우고 넘긴다
//   - 제출 검사(check): 아래 순서로 보고 처음 걸린 규칙으로 답한다
//     1. 요청 한도: 제출을 메서드와 클라이언트 IP마다 60초에 60번까지 받고, 넘으면 429로 답한다(counted, SubmitLimiter)
//     2. 본문의 표현: 셀프서비스 제출 경로(inspectedSubmitPaths)로 가는 GET 밖의 제출 본문이 policy가 값을 읽는 표현이
//     아니면 400 invalid_request_body(readableBody)
//     3. 식별자: GET 밖의 로그인·가입·인증·복구 제출의 식별자가 ASCII 밖의 문자를 담으면 400 invalid_identifier(identifierRefused)
//     4. 식별자의 요청 한도: GET 밖의 로그인·가입·인증·복구 제출을 같은 IP·경로·식별자마다 60초에 5번까지 받는다(identifierKey)
//     5. 쿼리 문자열: 셀프서비스 제출 경로의 쿼리 문자열에 flow 밖의 키가 있으면 400 invalid_request_body(queryRefused)
//     6. 게스트 handle 로그인: Guest가 켜져 있으면 GET 밖의 로그인 제출의 식별자가 둘 이상일 때 400 invalid_request_body,
//     식별자가 게스트 handle 도메인 주소면 게스트 제출로 본다(guestLoginRefusal)
//     7. 설정 제출의 세션: GET 밖의 설정 제출은 메일 복구 코드로 만든 세션의 비밀번호 변경과, Guest가 켜져 있으면
//     게스트 세션의 profile 제출만 넘긴다. Guest가 켜져 있으면 게스트 세션의 설정 제출을 게스트 제출로 본다(settingsRefusal)
//     8. 설정 제출의 요청 한도: 7을 통과한 설정 제출을 세션의 identity(없으면 클라이언트 IP)마다 60초에 10번까지 받는다
//     9. Turnstile: 게스트 제출은 X-Turnstile-Token이 Turnstile 확인을 통과해야 넘긴다(turnstileRefusal)
//     10. 게스트 주소: GET 밖의 인증·복구 제출의 email이 게스트 handle 도메인(guest.invalid) 주소면
//     400 address_not_accepted(guestAddressRefused, Guest와 상관없이)
//   - 소셜 로그인 제출: 검사를 통과한 GET 밖의 가입·로그인 제출 본문에서 traits.email을 빼고 넘긴다.
//     본문을 읽을 수 없으면 400 invalid_request_body(withoutOIDCEmail)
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
	"os"
	"strconv"
	"strings"
	"time"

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
	// Limiter가 nil이면 제출을 세지 않는다
	Limiter *SubmitLimiter
	// Sessions는 설정 제출의 세션을 찾는다
	Sessions *SessionLookup
	// Guest가 nil이면 게스트 규칙이 꺼져 있다
	Guest *Guest
	// AccessLog는 접근 기록을 쓰는 곳이다. nil이면 표준 출력이다
	AccessLog io.Writer
}

// request는 ext_proc 스트림 하나가 받은 Kratos 요청이다
type request struct {
	method, path, contentType string
	submitPath                string // 쿼리 문자열을 뗀 경로의 검사 경로(submitPath)
	clientIP                  string
	sessionToken              string // X-Session-Token
	turnstileToken            string // X-Turnstile-Token
	guest                     bool   // 게스트 handle 로그인이나 게스트 세션의 설정 제출(Turnstile을 확인한다)
	accessEvent               string // Kratos가 200으로 답하면 남길 접근 기록의 이벤트 (없으면 빈 값)
	status                    string // Kratos 응답 상태
	startsCourier             bool
}

// settingsSubmit은 GET 밖의 설정 제출인지 답한다
func (r *request) settingsSubmit() bool {
	return r.method != "GET" && r.submitPath == layout.SettingsSubmitPath
}

// readsBody는 본문을 다 받은 뒤에 검사할 요청인지 답한다
func (r *request) readsBody() bool {
	return r.method != "GET" && inspectedSubmitPaths[r.submitPath]
}

// Process는 HTTP 요청 하나의 ext_proc 스트림을 처리한다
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
		var resp *extprocv3.ProcessingResponse
		switch m := req.Request.(type) {
		case *extprocv3.ProcessingRequest_RequestHeaders:
			headers := m.RequestHeaders.GetHeaders()
			method := header(headers, ":method")
			path, toKratos := layout.KratosPath(header(headers, ":path"))
			if !toKratos {
				resp = &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_RequestHeaders{
					RequestHeaders: &extprocv3.HeadersResponse{},
				}}
				break
			}
			pathOnly := strings.SplitN(path, "?", 2)[0]
			r = request{
				method:         method,
				path:           path,
				contentType:    header(headers, "content-type"),
				submitPath:     submitPath(pathOnly),
				clientIP:       clientIP(headers, req.GetAttributes()),
				sessionToken:   header(headers, "x-session-token"),
				turnstileToken: header(headers, turnstileTokenHeader),
				startsCourier:  method == "POST" && mailFlowSubmitPaths[pathOnly],
			}
			if method == "POST" {
				r.accessEvent = accessEvents[r.submitPath]
			}
			resp = s.onRequestHeaders(stream.Context(), &r, m.RequestHeaders.GetEndOfStream())
			if continued := resp.GetRequestHeaders(); continued != nil {
				continued.Response = &extprocv3.CommonResponse{HeaderMutation: &extprocv3.HeaderMutation{
					RemoveHeaders: removedHeaders(headers, r.settingsSubmit()),
				}}
			}
		case *extprocv3.ProcessingRequest_RequestBody:
			resp = s.onRequestBody(stream.Context(), &r, m.RequestBody.GetBody())
		case *extprocv3.ProcessingRequest_ResponseHeaders:
			r.status = header(m.ResponseHeaders.GetHeaders(), ":status")
			if r.startsCourier && courierStatus(r.status) {
				if err := s.Courier.Start(stream.Context()); err != nil {
					log.Printf("courier 잡 실행 요청 실패: %v", err)
				}
			}
			resp = &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_ResponseHeaders{
				ResponseHeaders: &extprocv3.HeadersResponse{},
			}}
		case *extprocv3.ProcessingRequest_ResponseBody:
			if r.accessEvent != "" && r.status == "200" && m.ResponseBody.GetEndOfStream() {
				s.recordAccess(&r, m.ResponseBody.GetBody())
			}
			resp = &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_ResponseBody{
				ResponseBody: &extprocv3.BodyResponse{},
			}}
		default:
			return fmt.Errorf("처리하지 않는 메시지: %T", m)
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

// check는 요청을 검사해 넘기지 않을 요청이면 거절 응답을, 넘길 요청이면 넘길 본문을 돌려준다
func (s *Server) check(ctx context.Context, r *request, body []byte) (refusal *extprocv3.ProcessingResponse, forwarded []byte) {
	if s.Limiter != nil && counted(r) {
		if refusal := s.Limiter.refusal(r.method+" "+r.clientIP, submitLimit); refusal != nil {
			return refusal, nil
		}
	}
	if r.readsBody() && !readableBody(r.contentType, body) {
		return unreadableBody(), nil
	}
	if r.readsBody() && identifierRefused(r.submitPath, r.contentType, body) {
		return errorResponse(typev3.StatusCode_BadRequest, invalidIdentifierJSON), nil
	}
	if s.Limiter != nil && submitMethods[r.method] {
		if key, ok := identifierKey(r, body); ok {
			if refusal := s.Limiter.refusal(key, identifierSubmitLimit); refusal != nil {
				return refusal, nil
			}
		}
	}
	if queryRefused(r.method, r.path) {
		return unreadableBody(), nil
	}
	if refusal := s.guestLoginRefusal(r, body); refusal != nil {
		return refusal, nil
	}
	if r.settingsSubmit() {
		refusal, identityID, guest := s.settingsRefusal(ctx, r, body)
		if refusal != nil {
			return refusal, nil
		}
		r.guest = guest
		key := r.method + " settings ip " + r.clientIP
		if identityID != "" {
			key = r.method + " settings identity " + identityID
		}
		if s.Limiter != nil && submitMethods[r.method] {
			if refusal := s.Limiter.refusal(key, settingsSubmitLimit); refusal != nil {
				return refusal, nil
			}
		}
	}
	if refusal := s.turnstileRefusal(ctx, r); refusal != nil {
		return refusal, nil
	}
	if guestAddressRefused(r, body) {
		return errorResponse(typev3.StatusCode_BadRequest, addressNotAcceptedJSON), nil
	}
	if r.method != "GET" && oidcSubmitPaths[r.submitPath] {
		cleaned, ok := withoutOIDCEmail(r.contentType, body)
		if !ok {
			return unreadableBody(), nil
		}
		return nil, cleaned
	}
	return nil, body
}

// recordAccess는 Kratos가 200으로 답한 로그인·가입 응답 본문의 identity id로 접근 기록을 남긴다. 응답은 바꾸지 않는다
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
	return errorResponse(typev3.StatusCode_BadRequest, unreadableBodyJSON)
}

// errorResponse는 Kratos로 넘기지 않고 status와 JSON 본문으로 바로 답한다
func errorResponse(status typev3.StatusCode, body string) *extprocv3.ProcessingResponse {
	return &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_ImmediateResponse{
		ImmediateResponse: &extprocv3.ImmediateResponse{
			Status: &typev3.HttpStatus{Code: status},
			Headers: &extprocv3.HeaderMutation{SetHeaders: []*corev3.HeaderValueOption{{
				Header: &corev3.HeaderValue{Key: "content-type", RawValue: []byte("application/json")},
			}}},
			Body: []byte(body),
		},
	}}
}
