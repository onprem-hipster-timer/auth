// Package extproc는 Envoy가 ext_proc로 묻는 gRPC 서비스다. Kratos 공개 API 요청마다 열리는 스트림의 메시지를 policy의 요청으로
// 바꿔 규칙(policy.Rules)에 묻고, 판정을 Envoy가 읽는 메시지로 돌려준다. layout.IdentityPrefix 밖의 요청(Hydra로 간다)은 보지
// 않고 넘긴다(Envoy는 policy 서비스에 물은 뒤에 접두사를 뗀다).
//
//   - 요청 헤더: 바꾸지 않는다. 설정 변경의 Authorization은 Envoy가 제거한다(internal/config/envoyconfig)
//   - 제출 검사: 거절 응답은 Kratos로 전달하지 않고 바로 답한다. 규칙이 본문을 바꾸면 바꾼 본문과 그 길이의 Content-Length로 넘긴다.
//     넘기는 식별자 제출에는 식별자별 요청 제한의 키를 동적 메타데이터로 붙인다(identifierLimitMetadata). Envoy가 이 키로 센다
//   - 메일 제출: 규칙이 가린 메일 제출이 성공하면 응답을 내보내기 전에 Courier.Start를 부른다. 실패는 로그로만 남기고 응답은
//     그대로 내보낸다
//
// Hydra로 가는 요청 중 Envoy가 policy 서비스를 거치게 한 경로(layout.HydraAuthPath, layout.DiscoveryPaths)는 응답을 고친다(hydra.go).
//
// Envoy는 요청 헤더만 보내도록 설정돼 있다. 본문과 응답 헤더는 요청 헤더에 답하면서 필요한 요청에만 켠다(mode_override).
// 본문을 읽는 요청은 본문이 다 온 뒤에 검사한다.
package extproc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// Courier는 메일 제출이 성공했을 때 응답을 내보내기 전에 부른다(mailhook.Hook).
type Courier interface {
	Start(ctx context.Context) error
}

// Server는 ext_proc 서버다.
type Server struct {
	extprocv3.UnimplementedExternalProcessorServer
	// Rules는 요청을 판정하는 규칙이다
	Rules   policy.Rules
	Courier Courier
	// Issuer는 Hydra의 discovery 문서의 issuer와 같은 값이다. 인가 응답에 iss로 더한다
	Issuer string
	// ClientIDs가 nil이 아니면 client_id가 https 주소인 인가 요청과 토큰 요청을 다룬다(CLIENT_ID_METADATA_ENABLED)
	ClientIDs ClientIDs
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
		return s.onRequestHeadersMessage(ctx, r, m.RequestHeaders), nil
	case *extprocv3.ProcessingRequest_RequestBody:
		return s.onRequestBody(ctx, r, m.RequestBody.GetBody()), nil
	case *extprocv3.ProcessingRequest_ResponseHeaders:
		return s.onResponseHeaders(ctx, r, m.ResponseHeaders.GetHeaders()), nil
	case *extprocv3.ProcessingRequest_ResponseBody:
		return s.onHydraResponseBody(r, m.ResponseBody.GetBody()), nil
	default:
		return nil, fmt.Errorf("처리하지 않는 메시지: %T", m)
	}
}

// onRequestHeadersMessage는 요청 헤더로 r을 채워 검사한다. Kratos로 가지 않는 요청은 onHydraRequestHeaders로 답한다.
func (s *Server) onRequestHeadersMessage(
	ctx context.Context, r *request, msg *extprocv3.HttpHeaders,
) *extprocv3.ProcessingResponse {
	headers := msg.GetHeaders()
	method := header(headers, ":method")
	path, toKratos := layout.KratosPath(header(headers, ":path"))
	if !toKratos {
		return s.onHydraRequestHeaders(ctx, r, headers, msg.GetEndOfStream())
	}
	*r = request{Request: policy.Request{
		Method:         method,
		Path:           path,
		ContentType:    header(headers, contentTypeHeader),
		SessionToken:   header(headers, "x-session-token"),
		Cookie:         header(headers, "cookie"),
		TurnstileToken: header(headers, turnstileTokenHeader),
	}}
	r.startsCourier = r.MailSubmit()
	return s.onRequestHeaders(ctx, r, msg.GetEndOfStream())
}

// onResponseHeaders는 응답을 고치는 Hydra 요청이면 onHydraResponseHeaders로 답한다. 그 밖에는 Kratos 응답 상태를
// 기억하고, 메일 제출이 성공했으면 Courier.Start를 부른다.
func (s *Server) onResponseHeaders(
	ctx context.Context, r *request, headers *corev3.HeaderMap,
) *extprocv3.ProcessingResponse {
	if r.hydra != notRewritten {
		return s.onHydraResponseHeaders(r, headers)
	}
	r.status = header(headers, ":status")
	if r.startsCourier && policy.MailSubmitAccepted(r.status) {
		if err := s.Courier.Start(ctx); err != nil {
			log.Printf("메일 제출 훅 요청 실패: %v", err)
		}
	}
	return continueResponseHeaders()
}

// onRequestHeaders는 요청 헤더 단계의 응답이다. 거부하지 않으면 필요한 단계를 켠다.
func (s *Server) onRequestHeaders(ctx context.Context, r *request, endOfStream bool) *extprocv3.ProcessingResponse {
	mode := &extprocconfigv3.ProcessingMode{}
	if r.ReadsBody() && !endOfStream {
		mode.RequestBodyMode = extprocconfigv3.ProcessingMode_BUFFERED
	} else if refusal, _, _ := s.Rules.Check(ctx, &r.Request, nil); refusal != nil {
		// 본문이 없는 제출은 빈 본문으로 본다
		return refusalResponse(refusal)
	}
	if r.startsCourier {
		mode.ResponseHeaderMode = extprocconfigv3.ProcessingMode_SEND
	}
	return continueRequestHeaders(nil, mode)
}

func (s *Server) onRequestBody(ctx context.Context, r *request, body []byte) *extprocv3.ProcessingResponse {
	if r.readsBody {
		return s.onClientIDRequestBody(ctx, r, body)
	}
	refusal, cleaned, limitKey := s.Rules.Check(ctx, &r.Request, body)
	if refusal != nil {
		return refusalResponse(refusal)
	}
	resp := continueRequestBody(&extprocv3.CommonResponse{})
	if !bytes.Equal(cleaned, body) {
		resp = continueRequestBody(replacingBody(cleaned))
	}
	if limitKey != "" {
		resp.DynamicMetadata = identifierLimitMetadata(limitKey)
	}
	return resp
}

// identifierLimitMetadata는 Envoy의 식별자별 요청 제한이 읽는 동적 메타데이터다(layout.IdentifierLimitNamespace).
func identifierLimitMetadata(key string) *structpb.Struct {
	return &structpb.Struct{Fields: map[string]*structpb.Value{
		layout.IdentifierLimitNamespace: structpb.NewStructValue(&structpb.Struct{Fields: map[string]*structpb.Value{
			layout.IdentifierLimitKey: structpb.NewStringValue(key),
		}}),
	}}
}
