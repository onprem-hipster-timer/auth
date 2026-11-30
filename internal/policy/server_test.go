package policy

import (
	"context"
	"net"
	"sync"
	"testing"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

type fakeCourier struct {
	mu      sync.Mutex
	calls   int
	err     error
	release chan struct{} // 있으면 닫힐 때까지 Start가 돌아오지 않는다
}

func (c *fakeCourier) Start(context.Context) error {
	c.mu.Lock()
	c.calls++
	c.mu.Unlock()
	if c.release != nil {
		<-c.release
	}
	return c.err
}

// open은 courier를 쓰는 Server에 ext_proc 스트림 하나를 연다.
func open(t *testing.T, courier Courier) extprocv3.ExternalProcessor_ProcessClient {
	t.Helper()
	return streams(t, &Server{Courier: courier})()
}

// streams는 server를 띄우고, 부를 때마다 그 server에 ext_proc 스트림 하나를 여는 함수를 돌려준다.
func streams(t *testing.T, server *Server) func() extprocv3.ExternalProcessor_ProcessClient {
	t.Helper()
	conn := dial(t, server)
	return func() extprocv3.ExternalProcessor_ProcessClient {
		t.Helper()
		stream, err := extprocv3.NewExternalProcessorClient(conn).Process(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return stream
	}
}

// dial은 server를 NewGRPCServer로 띄우고 그 서버에 붙은 연결을 반환한다. 테스트가 끝나면 모두 닫는다.
func dial(t *testing.T, server *Server) *grpc.ClientConn {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	grpcServer := NewGRPCServer(server)
	go func() { _ = grpcServer.Serve(lis) }()
	t.Cleanup(grpcServer.Stop)
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func headerMap(pairs ...string) *corev3.HeaderMap {
	m := &corev3.HeaderMap{}
	for i := 0; i < len(pairs); i += 2 {
		m.Headers = append(m.Headers, &corev3.HeaderValue{Key: pairs[i], RawValue: []byte(pairs[i+1])})
	}
	return m
}

func requestHeaders(method, path, contentType string, endOfStream bool) *extprocv3.ProcessingRequest {
	return &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_RequestHeaders{
		RequestHeaders: &extprocv3.HttpHeaders{
			Headers:     headerMap(":method", method, ":path", path, "content-type", contentType),
			EndOfStream: endOfStream,
		},
	}}
}

func requestBody(body string) *extprocv3.ProcessingRequest {
	return &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_RequestBody{
		RequestBody: &extprocv3.HttpBody{Body: []byte(body), EndOfStream: true},
	}}
}

func exchange(t *testing.T, stream extprocv3.ExternalProcessor_ProcessClient, req *extprocv3.ProcessingRequest) *extprocv3.ProcessingResponse {
	t.Helper()
	if err := stream.Send(req); err != nil {
		t.Fatal(err)
	}
	resp, err := stream.Recv()
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// assertResponse는 resp가 want의 상태와 본문, Content-Type: application/json으로 바로 응답하는지 검사한다.
func assertResponse(t *testing.T, resp *extprocv3.ProcessingResponse, want Response) {
	t.Helper()
	immediate := resp.GetImmediateResponse()
	if immediate.GetStatus().GetCode() != want.Status || string(immediate.GetBody()) != want.Body {
		t.Fatalf("%d %s로 응답하지 않음: %v", want.Status, want.Body, resp)
	}
	set := immediate.GetHeaders().GetSetHeaders()
	if len(set) != 1 || set[0].GetHeader().GetKey() != "content-type" || string(set[0].GetHeader().GetRawValue()) != "application/json" {
		t.Fatalf("헤더가 다름: %v", set)
	}
}

func assertUnreadableBody(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	assertResponse(t, resp, invalidRequestBody)
}
