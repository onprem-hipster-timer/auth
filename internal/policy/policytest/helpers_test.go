package policytest

import (
	"context"
	"encoding/json/v2"
	"net"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/onprem-hipster-timer/auth/internal/policy"
)

const (
	formType = "application/x-www-form-urlencoded"
	jsonType = "application/json"
)

const multipartType = "multipart/form-data; boundary=b0"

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

func (c *fakeCourier) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls
}

// open은 courier를 쓰는 Server에 ext_proc 스트림 하나를 연다.
func open(t *testing.T, courier policy.Courier) extprocv3.ExternalProcessor_ProcessClient {
	t.Helper()
	return streams(t, &policy.Server{Courier: courier})()
}

// streams는 server를 띄우고, 부를 때마다 그 server에 ext_proc 스트림 하나를 여는 함수를 돌려준다.
func streams(t *testing.T, server *policy.Server) func() extprocv3.ExternalProcessor_ProcessClient {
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
func dial(t *testing.T, server *policy.Server) *grpc.ClientConn {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	grpcServer := policy.NewGRPCServer(server)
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

func responseHeaders(status string) *extprocv3.ProcessingRequest {
	return &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_ResponseHeaders{
		ResponseHeaders: &extprocv3.HttpHeaders{Headers: headerMap(":status", status)},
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
func assertResponse(t *testing.T, resp *extprocv3.ProcessingResponse, want policy.Response) {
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
	assertResponse(t, resp, policy.Response{Status: typev3.StatusCode_BadRequest, Body: `{"error":{"id":"invalid_request_body","code":400,` +
		`"status":"Bad Request","reason":"요청 본문을 읽을 수 없습니다."}}`})
}

func assertInvalidIdentifier(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	assertResponse(t, resp, policy.Response{Status: typev3.StatusCode_BadRequest, Body: `{"error":{"id":"invalid_identifier","code":400,` +
		`"status":"Bad Request","reason":"로그인 식별자와 이메일에는 ASCII 문자만 쓸 수 있습니다."}}`})
}

// submitBody는 요청 헤더를 보내 본문을 모아 받게 한 뒤 본문을 보내고 그 답을 돌려준다.
func submitBody(t *testing.T, stream extprocv3.ExternalProcessor_ProcessClient, method, path, contentType, body string) *extprocv3.ProcessingResponse {
	t.Helper()
	resp := exchange(t, stream, requestHeaders(method, path, contentType, false))
	if resp.GetModeOverride().GetRequestBodyMode() != extprocconfigv3.ProcessingMode_BUFFERED {
		t.Fatalf("본문을 모아 받지 않음: %v", resp)
	}
	return exchange(t, stream, requestBody(body))
}

func sourceAddress(address string) map[string]*structpb.Struct {
	return map[string]*structpb.Struct{"envoy.filters.http.ext_proc": {Fields: map[string]*structpb.Value{
		"source.address": structpb.NewStringValue(address),
	}}}
}

// 단위 테스트가 클라이언트 주소를 담는 헤더.
const testClientIPHeader = "x-client-ip"

// fromIP는 ip를 testClientIPHeader에 담은 본문 없는 요청 헤더다.
func fromIP(method, path, contentType, ip string) *extprocv3.ProcessingRequest {
	return &extprocv3.ProcessingRequest{
		Request: &extprocv3.ProcessingRequest_RequestHeaders{RequestHeaders: &extprocv3.HttpHeaders{
			Headers:     headerMap(":method", method, ":path", path, "content-type", contentType, testClientIPHeader, ip),
			EndOfStream: true,
		}},
		Attributes: sourceAddress("127.0.0.1:40000"),
	}
}

func headerValues(resp *extprocv3.ProcessingResponse) []*corev3.HeaderValue {
	var values []*corev3.HeaderValue
	for _, h := range resp.GetImmediateResponse().GetHeaders().GetSetHeaders() {
		values = append(values, h.GetHeader())
	}
	return values
}

func headerMapOf(resp *extprocv3.ProcessingResponse) *corev3.HeaderMap {
	return &corev3.HeaderMap{Headers: headerValues(resp)}
}

// header는 headers에서 이름이 name인 첫 헤더 값이다.
func header(headers *corev3.HeaderMap, name string) string {
	for _, h := range headers.GetHeaders() {
		if h.GetKey() == name {
			return string(h.GetRawValue())
		}
	}
	return ""
}

// newLimiter는 프로세스 메모리에 DefaultLimits로 세는 SubmitLimiter다.
func newLimiter() *policy.SubmitLimiter {
	return policy.NewSubmitLimiter(policy.NewMemoryLimitStore(), policy.DefaultLimits)
}

// jsonString은 s를 JSON 문자열로 쓴 것이다.
func jsonString(s string) string {
	out, _ := json.Marshal(s)
	return string(out)
}

func assertForwarded(t *testing.T, resp *extprocv3.ProcessingResponse) {
	t.Helper()
	if resp.GetRequestBody() == nil {
		t.Fatalf("넘기지 않음: %v", resp)
	}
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

// whoami는 토큰마다 정한 상태와 본문으로 /sessions/whoami에 답하는 Kratos 자리의 서버다. X-Session-Token이 없으면 Cookie
// 헤더 값으로 세션을 찾는다.
type whoami struct {
	mu       sync.Mutex
	sessions map[string]string // 토큰이나 Cookie 헤더 값 → 200 본문
	status   int               // 0이 아니면 이 상태로 답한다
	delay    time.Duration
	requests []*http.Request
}

func (k *whoami) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	k.mu.Lock()
	k.requests = append(k.requests, r)
	key := r.Header.Get("X-Session-Token")
	if key == "" {
		key = r.Header.Get("Cookie")
	}
	session, ok := k.sessions[key]
	status, delay := k.status, k.delay
	k.mu.Unlock()
	time.Sleep(delay)
	if status == http.StatusFound {
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
		return
	}
	if status != 0 {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(session))
		return
	}
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"id":"session_inactive"}}`))
		return
	}
	_, _ = w.Write([]byte(session))
}

func (k *whoami) calls() []*http.Request {
	k.mu.Lock()
	defer k.mu.Unlock()
	return slices.Clone(k.requests)
}
