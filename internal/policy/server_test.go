package policy

import (
	"context"
	"errors"
	"net"
	"slices"
	"sync"
	"testing"
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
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

func (c *fakeCourier) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls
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

func TestProcessQuery(t *testing.T) {
	t.Run("본문 없는 폼 로그인 제출의 쿼리 문자열에 flow 밖의 키가 있으면 요청 헤더에서 400 invalid_request_body로 답한다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		assertUnreadableBody(t, exchange(t, stream, requestHeaders("POST", "/identity/self-service/login?flow=a&identifier=b", formType, true)))
	})
	t.Run("본문 있는 로그인 제출의 쿼리 문자열에 flow 밖의 키가 있으면 본문을 받은 뒤 400 invalid_request_body로 답한다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		resp := exchange(t, stream, requestHeaders("POST", "/identity/self-service/login?flow=a&identifier=b", jsonType, false))
		if resp.GetModeOverride().GetRequestBodyMode() != extprocconfigv3.ProcessingMode_BUFFERED {
			t.Fatalf("본문을 모아 받지 않음: %v", resp)
		}
		assertUnreadableBody(t, exchange(t, stream, requestBody(`{"method":"password"}`)))
	})
	t.Run("로그인 GET에 flow만 있으면 본문도 응답도 보지 않고 넘긴다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		resp := exchange(t, stream, requestHeaders("GET", "/identity/self-service/login?flow=a", "", true))
		if resp.GetRequestHeaders() == nil {
			t.Fatalf("넘기지 않음: %v", resp)
		}
		mode := resp.GetModeOverride()
		if mode.GetRequestBodyMode() != extprocconfigv3.ProcessingMode_NONE || mode.GetResponseHeaderMode() != extprocconfigv3.ProcessingMode_DEFAULT {
			t.Fatalf("처리 모드가 바뀜: %v", mode)
		}
	})
}

func TestProcessOIDCBody(t *testing.T) {
	t.Run("소셜 가입 제출은 본문을 모아 받고 traits.email을 뺀 본문으로 바꾼다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		resp := exchange(t, stream, requestHeaders("POST", "/identity/self-service/registration?flow=a", jsonType, false))
		if resp.GetModeOverride().GetRequestBodyMode() != extprocconfigv3.ProcessingMode_BUFFERED {
			t.Fatalf("본문을 모아 받지 않음: %v", resp)
		}
		resp = exchange(t, stream, requestBody(`{"method":"oidc","traits":{"email":"a@b.c"}}`))
		common := resp.GetRequestBody().GetResponse()
		if got := common.GetBodyMutation().GetBody(); string(got) != `{"method":"oidc","traits":{}}` {
			t.Fatalf("본문이 다름: %q", got)
		}
		set := common.GetHeaderMutation().GetSetHeaders()
		if len(set) != 1 || set[0].GetHeader().GetKey() != "content-length" || string(set[0].GetHeader().GetRawValue()) != "29" {
			t.Fatalf("Content-Length가 다름: %v", set)
		}
	})
	t.Run("비밀번호 로그인 제출은 본문을 바꾸지 않는다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		exchange(t, stream, requestHeaders("POST", "/identity/self-service/login", formType, false))
		resp := exchange(t, stream, requestBody("method=password&identifier=a&traits.email=b"))
		if common := resp.GetRequestBody().GetResponse(); resp.GetRequestBody() == nil || common.GetBodyMutation() != nil || common.GetHeaderMutation() != nil {
			t.Fatalf("본문을 바꿈: %v", resp)
		}
	})
	t.Run("깨진 JSON 소셜 제출은 400 invalid_request_body로 답한다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		exchange(t, stream, requestHeaders("PUT", "/identity/self-service/login", jsonType, false))
		assertUnreadableBody(t, exchange(t, stream, requestBody(`{"method":`)))
	})
	t.Run("본문 없는 JSON 로그인 제출은 빈 본문으로 보고 400으로 답한다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		assertUnreadableBody(t, exchange(t, stream, requestHeaders("POST", "/identity/self-service/login", jsonType, true)))
	})
	t.Run("본문 없는 폼 로그인 제출은 본문을 기다리지 않고 넘긴다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		resp := exchange(t, stream, requestHeaders("POST", "/identity/self-service/login", formType, true))
		if resp.GetRequestHeaders() == nil || resp.GetModeOverride().GetRequestBodyMode() != extprocconfigv3.ProcessingMode_NONE {
			t.Fatalf("넘기지 않음: %v", resp)
		}
	})
	t.Run("가입 GET은 본문을 보지 않는다", func(t *testing.T) {
		stream := open(t, &fakeCourier{})
		resp := exchange(t, stream, requestHeaders("GET", "/identity/self-service/registration?flow=a", jsonType, true))
		if resp.GetModeOverride().GetRequestBodyMode() != extprocconfigv3.ProcessingMode_NONE {
			t.Fatalf("본문을 봄: %v", resp)
		}
	})
}

func TestProcessCourierStatus(t *testing.T) {
	statuses := []struct {
		status string
		calls  int
	}{{"200", 1}, {"303", 1}, {"400", 0}, {"422", 0}, {"500", 0}}
	for _, s := range statuses {
		t.Run("복구 POST의 Kratos 응답 상태가 "+s.status+"일 때 courier를 "+map[int]string{0: "부르지 않는다", 1: "한 번 부른다"}[s.calls], func(t *testing.T) {
			courier := &fakeCourier{}
			stream := open(t, courier)
			resp := exchange(t, stream, requestHeaders("POST", "/identity/self-service/recovery?flow=a", formType, false))
			if resp.GetModeOverride().GetResponseHeaderMode() != extprocconfigv3.ProcessingMode_SEND {
				t.Fatalf("응답 헤더를 받지 않음: %v", resp)
			}
			if resp = exchange(t, stream, responseHeaders(s.status)); resp.GetResponseHeaders() == nil {
				t.Fatalf("응답을 내보내지 않음: %v", resp)
			}
			if courier.count() != s.calls {
				t.Fatalf("courier 호출 %d번", courier.count())
			}
		})
	}
	paths := []struct {
		name, method, path string
	}{
		{"인증 GET은", "GET", "/identity/self-service/verification?flow=a&code=1"},
		{"설정 PUT은", "PUT", "/identity/self-service/settings?flow=a"},
		{"로그아웃 DELETE는", "DELETE", "/identity/self-service/logout/api"},
		{"끝에 슬래시가 붙은 복구 POST는", "POST", "/identity/self-service/recovery/"},
		{"대문자가 섞인 복구 POST는", "POST", "/identity/self-service/Recovery"},
	}
	for _, p := range paths {
		t.Run(p.name+" 응답 헤더를 받지 않는다", func(t *testing.T) {
			stream := open(t, &fakeCourier{})
			resp := exchange(t, stream, requestHeaders(p.method, p.path, formType, true))
			if resp.GetModeOverride().GetResponseHeaderMode() != extprocconfigv3.ProcessingMode_DEFAULT {
				t.Fatalf("응답 헤더를 받음: %v", resp)
			}
		})
	}
}

func TestProcessCourierRefused(t *testing.T) {
	t.Run("응답 헤더를 받지 않은 로그인 POST에 응답 헤더가 와도 courier를 부르지 않는다", func(t *testing.T) {
		courier := &fakeCourier{}
		stream := open(t, courier)
		exchange(t, stream, requestHeaders("POST", "/identity/self-service/login?flow=a", formType, true))
		if resp := exchange(t, stream, responseHeaders("200")); resp.GetResponseHeaders() == nil {
			t.Fatalf("응답을 내보내지 않음: %v", resp)
		}
		if courier.count() != 0 {
			t.Fatalf("courier 호출 %d번", courier.count())
		}
	})
	t.Run("쿼리 문자열로 거절한 복구 POST는 응답 헤더가 와도 courier를 부르지 않는다", func(t *testing.T) {
		courier := &fakeCourier{}
		stream := open(t, courier)
		assertUnreadableBody(t, exchange(t, stream, requestHeaders("POST", "/identity/self-service/recovery?flow=a&email=x", formType, true)))
		exchange(t, stream, responseHeaders("200"))
		if courier.count() != 0 {
			t.Fatalf("courier 호출 %d번", courier.count())
		}
	})
	t.Run("본문으로 거절한 소셜 가입 POST는 응답 헤더가 와도 courier를 부르지 않는다", func(t *testing.T) {
		courier := &fakeCourier{}
		stream := open(t, courier)
		exchange(t, stream, requestHeaders("POST", "/identity/self-service/registration?flow=a", jsonType, false))
		assertUnreadableBody(t, exchange(t, stream, requestBody(`{"method":`)))
		exchange(t, stream, responseHeaders("200"))
		if courier.count() != 0 {
			t.Fatalf("courier 호출 %d번", courier.count())
		}
	})
}

func TestProcessCourierFailure(t *testing.T) {
	t.Run("courier가 실패해도 응답은 그대로 내보낸다", func(t *testing.T) {
		courier := &fakeCourier{err: errors.New("실패")}
		stream := open(t, courier)
		exchange(t, stream, requestHeaders("POST", "/identity/self-service/verification", formType, true))
		resp := exchange(t, stream, responseHeaders("200"))
		if resp.GetResponseHeaders() == nil || resp.GetResponseHeaders().GetResponse() != nil {
			t.Fatalf("응답을 바꿈: %v", resp)
		}
		if courier.count() != 1 {
			t.Fatalf("courier 호출 %d번", courier.count())
		}
	})
	t.Run("courier가 늦으면 끝날 때까지 응답을 내보내지 않는다", func(t *testing.T) {
		courier := &fakeCourier{release: make(chan struct{})}
		stream := open(t, courier)
		exchange(t, stream, requestHeaders("POST", "/identity/self-service/verification?flow=a", formType, true))
		if err := stream.Send(responseHeaders("200")); err != nil {
			t.Fatal(err)
		}
		got := make(chan *extprocv3.ProcessingResponse, 1)
		go func() {
			resp, _ := stream.Recv()
			got <- resp
		}()
		select {
		case resp := <-got:
			t.Fatalf("courier가 끝나기 전에 답함: %v", resp)
		case <-time.After(300 * time.Millisecond):
		}
		close(courier.release)
		select {
		case resp := <-got:
			if resp.GetResponseHeaders() == nil {
				t.Fatalf("응답을 내보내지 않음: %v", resp)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("courier가 끝난 뒤에도 답하지 않음")
		}
	})
}

// sentHeaders는 path로 가는 GET의 요청 헤더다. 클라이언트 주소 헤더와 그 밖의 헤더, 겹친 헤더와 대소문자가 다른 헤더를 담는다.
func sentHeaders(path string) *extprocv3.ProcessingRequest {
	return &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_RequestHeaders{
		RequestHeaders: &extprocv3.HttpHeaders{EndOfStream: true, Headers: headerMap(
			":method", "GET", ":path", path, ":authority", "api.example.com",
			"x-session-token", "ory_st_a", "authorization", "Bearer a", "accept", "application/json",
			"content-type", "application/json", "x-forwarded-host", "api.example.com", "x-forwarded-proto", "https",
			"x-client-ip", "203.0.113.7", "content-length", "0",
			"cookie", "a=1", "cookie", "b=2", "Cookie", "c=3", "x-origin-verify", "s", "x-turnstile-token", "t",
			"x-forwarded-for", "203.0.113.9", "user-agent", "u", "x-request-id", "r", "x-envoy-original-path", "/identity/x",
			"true-client-ip", "203.0.113.10", "X-Real-IP", "203.0.113.11", "x-real-ip", "203.0.113.12", "cf-connecting-ip", "203.0.113.13",
			"cf-ipcity", "c", "cf-ipcountry", "k",
		)},
	}}
}

func TestProcessHeaders(t *testing.T) {
	t.Run("Kratos로 가는 요청은 클라이언트 주소 헤더만 겹친 것과 대소문자가 다른 것까지 제거한다", func(t *testing.T) {
		resp := exchange(t, open(t, &fakeCourier{}), sentHeaders("/identity/sessions/whoami"))
		got := resp.GetRequestHeaders().GetResponse().GetHeaderMutation().GetRemoveHeaders()
		want := []string{"x-forwarded-for", "true-client-ip", "x-real-ip", "x-real-ip", "cf-connecting-ip", "cf-ipcity", "cf-ipcountry"}
		if !slices.Equal(got, want) {
			t.Fatalf("제거하는 헤더: %v", got)
		}
	})
	t.Run("ForwardHeaders에 지정한 클라이언트 주소 헤더는 제거하지 않는다", func(t *testing.T) {
		forward, err := ParseForwardHeaders("True-Client-IP, x-real-ip")
		if err != nil {
			t.Fatal(err)
		}
		resp := exchange(t, streams(t, &Server{Courier: &fakeCourier{}, ForwardHeaders: forward})(), sentHeaders("/identity/sessions/whoami"))
		got := resp.GetRequestHeaders().GetResponse().GetHeaderMutation().GetRemoveHeaders()
		want := []string{"x-forwarded-for", "cf-connecting-ip", "cf-ipcity", "cf-ipcountry"}
		if !slices.Equal(got, want) {
			t.Fatalf("제거하는 헤더: %v", got)
		}
	})
	t.Run("클라이언트 주소를 읽는 헤더를 설정해도 제거하는 헤더는 같다", func(t *testing.T) {
		resp := exchange(t, streams(t, &Server{Courier: &fakeCourier{}, ClientIPHeader: "x-forwarded-for"})(), sentHeaders("/identity/sessions/whoami"))
		if got := resp.GetRequestHeaders().GetResponse().GetHeaderMutation().GetRemoveHeaders(); !slices.Contains(got, "x-forwarded-for") || slices.Contains(got, "x-client-ip") {
			t.Fatalf("제거하는 헤더: %v", got)
		}
	})
}

func TestProcessHeadersPrefix(t *testing.T) {
	t.Run("Hydra로 가는 요청은 헤더를 지우지 않고 넘긴다", func(t *testing.T) {
		resp := exchange(t, open(t, &fakeCourier{}), sentHeaders("/oauth2/token"))
		if resp.GetRequestHeaders() == nil || resp.GetRequestHeaders().GetResponse() != nil || resp.GetModeOverride() != nil {
			t.Fatalf("Hydra 요청을 바꿈: %v", resp)
		}
	})
	hydraPaths := []string{
		"/self-service/login?x=1",
		"/identity",
		"/identity?x=/identity/self-service/login",
		"/Identity/self-service/login?x=1",
		"/identity%2Fself-service/login?x=1",
		"//identity/self-service/login?x=1",
		"/identityx/self-service/login?x=1",
	}
	for _, path := range hydraPaths {
		t.Run("접두사 밖의 "+path+" POST는 깨진 본문이어도 본문을 받지 않고 헤더를 그대로 두고 넘긴다", func(t *testing.T) {
			resp := exchange(t, open(t, &fakeCourier{}), requestHeaders("POST", path, jsonType, false))
			if resp.GetRequestHeaders() == nil || resp.GetRequestHeaders().GetResponse() != nil || resp.GetModeOverride() != nil {
				t.Fatalf("Hydra 요청을 바꿈: %v", resp)
			}
		})
	}
	t.Run("접두사 아래의 /identity/identity/self-service/login은 Kratos 쪽 /identity/self-service/login이라 검사하지 않고 넘긴다", func(t *testing.T) {
		resp := exchange(t, open(t, &fakeCourier{}), requestHeaders("POST", "/identity/identity/self-service/login?x=1", jsonType, true))
		if resp.GetRequestHeaders() == nil {
			t.Fatalf("넘기지 않음: %v", resp)
		}
	})
	t.Run("접두사 아래의 로그인 제출은 쿼리 문자열 규칙으로 거절한다", func(t *testing.T) {
		assertUnreadableBody(t, exchange(t, open(t, &fakeCourier{}), requestHeaders("POST", "/identity/self-service/login?x=1", formType, true)))
	})
	t.Run("본문을 모아 받는 소셜 가입 제출도 요청 헤더 단계에서 헤더를 제거한다", func(t *testing.T) {
		resp := exchange(t, open(t, &fakeCourier{}), &extprocv3.ProcessingRequest{Request: &extprocv3.ProcessingRequest_RequestHeaders{
			RequestHeaders: &extprocv3.HttpHeaders{Headers: headerMap(
				":method", "POST", ":path", "/identity/self-service/registration?flow=a", "content-type", jsonType, "x-forwarded-for", "203.0.113.1",
			)},
		}})
		got := resp.GetRequestHeaders().GetResponse().GetHeaderMutation().GetRemoveHeaders()
		if resp.GetModeOverride().GetRequestBodyMode() != extprocconfigv3.ProcessingMode_BUFFERED || !slices.Equal(got, []string{"x-forwarded-for"}) {
			t.Fatalf("응답이 다름: %v", resp)
		}
	})
}
