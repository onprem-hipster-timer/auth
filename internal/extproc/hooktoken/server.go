package hooktoken

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthgrpc "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// server는 훅 리스너의 ext_proc 서비스다.
type server struct {
	extprocv3.UnimplementedExternalProcessorServer
	tokens *Tokens
}

// NewGRPCServer는 tokens의 토큰으로 훅 요청의 Authorization을 바꾸는 ext_proc 서비스를 등록한 gRPC 서버다. 같은 서버는 표준
// gRPC 상태 확인(grpc.health.v1)의 전체 서비스("") 요청에 Hydra를 호출하지 않고 SERVING으로 응답한다.
func NewGRPCServer(tokens *Tokens) *grpc.Server {
	g := grpc.NewServer()
	extprocv3.RegisterExternalProcessorServer(g, &server{tokens: tokens})
	status := health.NewServer()
	status.SetServingStatus("", healthgrpc.HealthCheckResponse_SERVING)
	healthgrpc.RegisterHealthServer(g, status)
	return g
}

// Process는 훅 요청 하나의 ext_proc 스트림을 처리한다. Envoy는 요청 헤더만 보낸다(internal/config/envoyconfig).
func (s *server) Process(stream extprocv3.ExternalProcessor_ProcessServer) error {
	for {
		req, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if req.GetRequestHeaders() == nil {
			return fmt.Errorf("처리하지 않는 메시지: %T", req.GetRequest())
		}
		if err := stream.Send(s.authorize(stream.Context())); err != nil {
			return err
		}
	}
}

// authorize는 요청 헤더 메시지의 답이다. layout.HookTokenTimeout 안에 토큰을 받으면 Authorization을 Bearer 토큰으로 바꾸고(받은
// 값이 있어도 바꾼다), 받지 못하면 요청을 전달하지 않고 401로 응답한다.
func (s *server) authorize(ctx context.Context) *extprocv3.ProcessingResponse {
	ctx, cancel := context.WithTimeout(ctx, layout.HookTokenTimeout)
	defer cancel()
	token, err := s.tokens.Token(ctx)
	if err != nil {
		log.Printf("훅 요청 토큰을 받지 못해 401로 응답함: %v", err)
		return &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_ImmediateResponse{
			ImmediateResponse: &extprocv3.ImmediateResponse{Status: &typev3.HttpStatus{Code: typev3.StatusCode_Unauthorized}},
		}}
	}
	authorization := &corev3.HeaderValueOption{
		Header:       &corev3.HeaderValue{Key: "authorization", RawValue: []byte("Bearer " + token)},
		AppendAction: corev3.HeaderValueOption_OVERWRITE_IF_EXISTS_OR_ADD,
	}
	return &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_RequestHeaders{
		RequestHeaders: &extprocv3.HeadersResponse{Response: &extprocv3.CommonResponse{
			HeaderMutation: &extprocv3.HeaderMutation{SetHeaders: []*corev3.HeaderValueOption{authorization}},
		}},
	}}
}
