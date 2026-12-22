package hooktoken

import (
	"bytes"
	"log"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthgrpc "google.golang.org/grpc/health/grpc_health_v1"
)

// connect는 tokens로 hook-client를 루프백 주소에 띄우고 그 서비스에 붙은 연결을 반환한다. 테스트가 끝나면 모두 닫는다.
func connect(t *testing.T, tokens *Tokens) *grpc.ClientConn {
	t.Helper()
	var lc net.ListenConfig
	lis, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := NewGRPCServer(tokens)
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// hookRequest는 conn의 서비스에 Envoy처럼 훅 요청 하나의 요청 헤더(authorization이 있으면 그 값을 함께)를 보내고 답을 받는다.
func hookRequest(t *testing.T, conn *grpc.ClientConn, authorization string) *extprocv3.ProcessingResponse {
	t.Helper()
	stream, err := extprocv3.NewExternalProcessorClient(conn).Process(t.Context())
	require.NoError(t, err)
	headers := []*corev3.HeaderValue{
		{Key: ":method", RawValue: []byte("POST")}, {Key: ":path", RawValue: []byte("/login")},
	}
	if authorization != "" {
		headers = append(headers, &corev3.HeaderValue{Key: "authorization", RawValue: []byte(authorization)})
	}
	require.NoError(t, stream.Send(&extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_RequestHeaders{
		RequestHeaders: &extprocv3.HttpHeaders{Headers: &corev3.HeaderMap{Headers: headers}},
	}}))
	resp, err := stream.Recv()
	require.NoError(t, err)
	require.NoError(t, stream.CloseSend())
	return resp
}

// requireAuthorization은 resp가 요청을 넘기며 Authorization을 Bearer token으로 바꾸는(있으면 덮어쓰는) 답인지 확인한다.
func requireAuthorization(t *testing.T, resp *extprocv3.ProcessingResponse, token string) {
	t.Helper()
	require.Nil(t, resp.GetImmediateResponse())
	mutation := resp.GetRequestHeaders().GetResponse().GetHeaderMutation()
	require.Empty(t, mutation.GetRemoveHeaders())
	require.Len(t, mutation.GetSetHeaders(), 1)
	set := mutation.GetSetHeaders()[0]
	require.Equal(t, "authorization", set.GetHeader().GetKey())
	require.Equal(t, "Bearer "+token, string(set.GetHeader().GetRawValue()))
	require.Equal(t, corev3.HeaderValueOption_OVERWRITE_IF_EXISTS_OR_ADD, set.GetAppendAction())
}

// requireRefused는 resp가 요청을 넘기지 않고 본문 없이 401로 응답하는 답인지 확인한다.
func requireRefused(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	require.Nil(t, resp.GetRequestHeaders())
	require.Equal(t, typev3.StatusCode_Unauthorized, resp.GetImmediateResponse().GetStatus().GetCode())
	require.Empty(t, resp.GetImmediateResponse().GetBody())
}

func TestServer(t *testing.T) {
	h := newFakeHydra(600)
	tokens, _ := newTokens(t, h)
	conn := connect(t, tokens)

	t.Run("상태 확인에 Hydra를 호출하지 않고 SERVING으로 답한다", func(t *testing.T) {
		for range 3 {
			resp, err := healthgrpc.NewHealthClient(conn).Check(t.Context(), &healthgrpc.HealthCheckRequest{})
			require.NoError(t, err)
			require.Equal(t, healthgrpc.HealthCheckResponse_SERVING, resp.GetStatus())
		}
		require.Empty(t, h.take())
	})
	t.Run("받은 Authorization이 있어도 Hydra가 준 토큰으로 바꾸고, 다음 훅 요청에도 같은 토큰을 넣는다", func(t *testing.T) {
		requireAuthorization(t, hookRequest(t, conn, "Bearer other"), "tok-1")
		requireAuthorization(t, hookRequest(t, conn, ""), "tok-1")
		require.Equal(t, []string{deleteCall, createCall, tokenCall}, h.take())
	})
}

func TestServerRefusal(t *testing.T) {
	h := newFakeHydra(600)
	tokens, clock := newTokens(t, h)
	conn := connect(t, tokens)
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	t.Run("토큰을 받지 못하면 받은 Authorization을 넘기지 않고 401로 응답하고, 다음 훅 요청은 다시 받는다", func(t *testing.T) {
		h.set(func(h *fakeHydra) { h.tokenStatus = http.StatusServiceUnavailable })
		requireRefused(t, hookRequest(t, conn, "Bearer other"))
		h.set(func(h *fakeHydra) { h.tokenStatus = 0 })
		requireAuthorization(t, hookRequest(t, conn, "Bearer other"), "tok-1")
	})
	t.Run("Hydra가 응답하지 않고 연결을 끊으면 401로 응답한다", func(t *testing.T) {
		clock.advance(time.Hour)
		h.set(func(h *fakeHydra) { h.hangUp = true })
		requireRefused(t, hookRequest(t, conn, ""))
	})
	t.Run("등록, 토큰 발급, 거절을 기록한 로그에 비밀 값과 토큰이 없다", func(t *testing.T) {
		require.Contains(t, logs.String(), "훅 클라이언트 kratos-hook를 Hydra에 등록함")
		require.Contains(t, logs.String(), "401")
		require.NotContains(t, logs.String(), testSecret)
		require.NotContains(t, logs.String(), "tok-")
	})
}
