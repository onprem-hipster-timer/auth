//go:build integration

// Envoy 이미지와 deploy/envoy.json으로 policy 서비스를 거치는 요청을 확인한다.
// Envoy와 같은 네트워크 네임스페이스에서 돌아야 한다(integration/compose.yaml에 실행 명령이 있다).
//
// 테스트가 policy 서비스(127.0.0.1:9000)를 띄우고 127.0.0.1:8080의 Envoy로 요청한다. TestEnvoyWithPolicy는 Kratos·Hydra 자리에
// 기록용 서버(127.0.0.1:4433, 127.0.0.1:4444)를 띄우고, TestEnvoyWithKratos는 127.0.0.1:4433의 Kratos 이미지로 요청한다.
// 두 테스트 모두 게스트 규칙을 켜고 Turnstile siteverify 자리에 기록용 서버(127.0.0.1의 빈 포트)를 띄운다.
package integration

import (
	"context"
	"io"
	"maps"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"google.golang.org/grpc"

	"github.com/onprem-hipster-timer/auth/internal/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

var envoyURL = "http://127.0.0.1:" + strconv.Itoa(layout.ListenPort)

// 로그인 제출의 flow 값마다 기록용 Kratos가 돌려주는 본문 (rejected는 400으로 답한다).
var loginResponses = map[string]string{
	"identity": `{"session_token":"t","session":{"identity":{"id":"identity-1"}}}`,
	"big":      `{"session":{"identity":{"id":"identity-big"}},"padding":"` + strings.Repeat("p", 300_000) + `"}`,
	"huge":     `{"session":{"identity":{"id":"identity-huge"}},"padding":"` + strings.Repeat("p", 3_000_000) + `"}`,
	"text":     "not json",
	"rejected": `{"session":{"identity":{"id":"identity-rejected"}}}`,
}

// lines는 접근 기록을 줄 단위로 모은다.
type lines struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (l *lines) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

// take는 지금까지 받은 줄을 돌려주고 비운다.
func (l *lines) take() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	got := strings.Fields(l.buf.String())
	l.buf.Reset()
	return got
}

// received는 기록용 서버가 받은 요청이다.
type received struct {
	method, uri, contentLength, transferEncoding, body string
	host                                               string
	header                                             http.Header
}

type upstream struct {
	mu       sync.Mutex
	requests []received
}

func (u *upstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	u.mu.Lock()
	u.requests = append(u.requests, received{
		r.Method, r.RequestURI, r.Header.Get("Content-Length"), strings.Join(r.TransferEncoding, ","), string(body),
		r.Host, r.Header,
	})
	u.mu.Unlock()
	switch r.URL.Path {
	case "/cookie":
		w.Header().Add("Set-Cookie", "a=1; Path=/; HttpOnly")
		w.Header().Add("Set-Cookie", "b=2; Path=/")
	case "/redirect":
		w.Header().Set("Location", "https://app.example.com/login?flow=f1")
		w.WriteHeader(http.StatusSeeOther)
		return
	case "/slow":
		time.Sleep(16 * time.Second)
	case "/self-service/login":
		if body, ok := loginResponses[r.URL.Query().Get("flow")]; ok {
			if r.URL.Query().Get("flow") == "rejected" {
				w.WriteHeader(http.StatusBadRequest)
			}
			_, _ = w.Write([]byte(body))
			return
		}
	case "/sessions/whoami":
		switch r.Header.Get("X-Session-Token") {
		case "recovery":
			_, _ = w.Write([]byte(`{"identity":{"id":"identity-1"},"authentication_methods":[{"method":"code_recovery"}]}`))
			return
		case "slow":
			time.Sleep(16 * time.Second)
		case "guest-slow":
			time.Sleep(14500 * time.Millisecond)
			fallthrough
		case "guest":
			_, _ = w.Write([]byte(`{"identity":{"id":"guest-1","schema_id":"guest"},"authentication_methods":[{"method":"password"}]}`))
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"upstream":true}`))
}

// take는 지금까지 받은 요청을 돌려주고 비운다.
func (u *upstream) take() []received {
	u.mu.Lock()
	defer u.mu.Unlock()
	got := u.requests
	u.requests = nil
	return got
}

// delayHeadersAnswer는 요청에 X-Test-Policy-Delay(time.ParseDuration으로 읽는 값)가 있으면 policy 서비스가 그 요청 헤더에
// 답하는 것을 그만큼 늦춘다.
func delayHeadersAnswer(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	return handler(srv, &delayedStream{ServerStream: ss})
}

type delayedStream struct {
	grpc.ServerStream
	delay time.Duration
}

func (d *delayedStream) RecvMsg(m any) error {
	err := d.ServerStream.RecvMsg(m)
	if req, ok := m.(*extprocv3.ProcessingRequest); ok {
		for _, h := range req.GetRequestHeaders().GetHeaders().GetHeaders() {
			if h.GetKey() == "x-test-policy-delay" {
				d.delay, _ = time.ParseDuration(string(h.GetRawValue()))
			}
		}
	}
	return err
}

func (d *delayedStream) SendMsg(m any) error {
	if resp, ok := m.(*extprocv3.ProcessingResponse); ok && resp.GetRequestHeaders() != nil {
		time.Sleep(d.delay)
	}
	return d.ServerStream.SendMsg(m)
}

// siteverify는 Turnstile siteverify 자리의 서버다. 받은 토큰을 기록하고, reject로 시작하는 토큰은 통과시키지 않고,
// slow로 시작하는 토큰은 4.7초 뒤에 통과시킨다.
type siteverify struct {
	mu     sync.Mutex
	tokens []string
}

func (s *siteverify) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	token := r.PostFormValue("response")
	s.mu.Lock()
	s.tokens = append(s.tokens, token)
	s.mu.Unlock()
	if strings.HasPrefix(token, "slow") {
		time.Sleep(4700 * time.Millisecond)
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"success":` + strconv.FormatBool(!strings.HasPrefix(token, "reject")) + `}`))
}

// take는 지금까지 받은 토큰을 돌려주고 비운다.
func (s *siteverify) take() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	got := s.tokens
	s.tokens = nil
	return got
}

// newSiteverify는 siteverify를 띄우고 그 주소를 돌려준다.
func newSiteverify(t *testing.T) (*siteverify, string) {
	t.Helper()
	sv := &siteverify{}
	lis := listen(t, 0)
	server := &http.Server{Handler: sv}
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(func() { _ = server.Close() })
	return sv, "http://" + lis.Addr().String() + "/turnstile/v0/siteverify"
}

// courier는 부를 때마다 calls로 알리고, hold로 막아 두면 풀릴 때까지 돌아오지 않는다.
type courier struct {
	calls chan struct{}
	mu    sync.Mutex
	gate  chan struct{}
}

func newCourier() *courier {
	gate := make(chan struct{})
	close(gate)
	return &courier{calls: make(chan struct{}, 16), gate: gate}
}

func (c *courier) Start(context.Context) error {
	c.mu.Lock()
	gate := c.gate
	c.mu.Unlock()
	c.calls <- struct{}{}
	<-gate
	return nil
}

// hold는 다음 호출부터 막아 두고, 푸는 함수를 돌려준다.
func (c *courier) hold() (release func()) {
	gate := make(chan struct{})
	c.mu.Lock()
	c.gate = gate
	c.mu.Unlock()
	return func() { close(gate) }
}

// count는 지금까지의 호출 수를 돌려주고 비운다.
func (c *courier) count() int {
	n := 0
	for {
		select {
		case <-c.calls:
			n++
		default:
			return n
		}
	}
}

func listen(t *testing.T, port int) net.Listener {
	t.Helper()
	lis, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		t.Fatal(err)
	}
	return lis
}

func TestEnvoyWithPolicy(t *testing.T) {
	kratos := &upstream{}
	kratosServer := &http.Server{Handler: kratos}
	kratosListener := listen(t, layout.KratosPort)
	go func() { _ = kratosServer.Serve(kratosListener) }()
	t.Cleanup(func() { _ = kratosServer.Close() })

	hydra := &upstream{}
	hydraServer := &http.Server{Handler: hydra}
	hydraListener := listen(t, layout.HydraPort)
	go func() { _ = hydraServer.Serve(hydraListener) }()
	t.Cleanup(func() { _ = hydraServer.Close() })

	mail := newCourier()
	access := &lines{}
	turnstile, verifyURL := newSiteverify(t)
	policyServer := grpc.NewServer(grpc.StreamInterceptor(delayHeadersAnswer))
	extprocv3.RegisterExternalProcessorServer(policyServer, &policy.Server{
		Courier:        mail,
		Limiter:        policy.NewSubmitLimiter(),
		Sessions:       policy.NewSessionLookup("http://127.0.0.1:" + strconv.Itoa(layout.KratosPort)),
		AccessLog:      access,
		Guest:          &policy.Guest{SchemaID: "guest", Turnstile: policy.NewTurnstile(verifyURL, "integration-secret")},
		ClientIPHeader: "x-client-ip",
		ForwardHeaders: map[string]bool{"x-client-ip": true},
	})
	policyListener := listen(t, layout.PolicyPort)
	go func() { _ = policyServer.Serve(policyListener) }()
	t.Cleanup(policyServer.Stop)

	waitForEnvoy(t, "/identity/health/ready")
	kratos.take()

	routes := []struct {
		path     string
		toKratos bool
		received string
	}{
		{"/identity/x", true, "/x"},
		{"/identity/", true, "/"},
		{"/identity/identity/x", true, "/identity/x"},
		{"/identity/x?next=/identity/y", true, "/x?next=/identity/y"},
		{"/x", false, "/x"},
		{"/identity", false, "/identity"},
		{"/Identity/x", false, "/Identity/x"},
		{"/identity%2Fx", false, "/identity%2Fx"},
		{"/x?next=/identity/y", false, "/x?next=/identity/y"},
		{"/.well-known/anything", false, "/.well-known/anything"},
		{"/health/ready", false, "/health/ready"},
		{"/identity/../oauth2/token", false, "/oauth2/token"},
		{"/a/../identity/x", true, "/x"},
	}
	for _, r := range routes {
		name := map[bool]string{true: "Kratos에만", false: "Hydra에만"}[r.toKratos]
		t.Run(r.path+" GET은 "+name+" "+r.received+"로 닿는다", func(t *testing.T) {
			do(t, "GET", r.path, "", "")
			atHydra, atKratos := hydra.take(), kratos.take()
			reached, missed := atHydra, atKratos
			if r.toKratos {
				reached, missed = atKratos, atHydra
			}
			if len(reached) != 1 || reached[0].uri != r.received || len(missed) != 0 {
				t.Fatalf("Hydra가 받은 요청: %+v, Kratos가 받은 요청: %+v", atHydra, atKratos)
			}
		})
	}

	t.Run("Envoy가 정규화하면 접두사 아래가 되는 /a/../identity/self-service/login 제출은 policy가 검사해 400으로 거절한다", func(t *testing.T) {
		resp := do(t, "POST", "/a/../identity/self-service/login?x=1", "application/x-www-form-urlencoded", "")
		if got := kratos.take(); resp.status != 400 || len(got) != 0 {
			t.Fatalf("응답 %+v, Kratos가 받은 요청: %+v", resp, got)
		}
	})

	t.Run("Kratos로 가는 요청은 허용 목록의 헤더만 Kratos 주소의 Host로 닿는다", func(t *testing.T) {
		resp := send("GET", "/identity/sessions/whoami", http.Header{
			"X-Session-Token":       {"ory_st_abc"},
			"Authorization":         {"Bearer ory_st_abc"},
			"Accept":                {"application/json"},
			"X-Forwarded-Host":      {"api.example.com"},
			"X-Forwarded-Proto":     {"https"},
			"X-Client-Ip":           {"203.0.113.7"},
			"Cookie":                {"ory_kratos_session=s1"},
			"X-Origin-Verify":       {"secret"},
			"X-Turnstile-Token":     {"t1"},
			"X-Forwarded-For":       {"203.0.113.9"},
			"X-Request-Id":          {"r1"},
			"X-Envoy-Original-Path": {"/x"},
			"User-Agent":            {"test"},
		}, "")
		got := kratos.take()
		t.Logf("응답 %d, Kratos가 받은 요청: %+v", resp.status, got)
		want := http.Header{
			"X-Session-Token":   {"ory_st_abc"},
			"Authorization":     {"Bearer ory_st_abc"},
			"Accept":            {"application/json"},
			"X-Forwarded-Host":  {"api.example.com"},
			"X-Forwarded-Proto": {"https"},
			"X-Client-Ip":       {"203.0.113.7"},
		}
		if resp.status != 200 || len(got) != 1 || got[0].host != "127.0.0.1:4433" || !maps.EqualFunc(got[0].header, want, slices.Equal) {
			t.Fatalf("Kratos가 받은 요청이 다름: %+v", got)
		}
	})

	t.Run("X-Forwarded-Proto 없이 보낸 요청은 Envoy가 붙인 X-Forwarded-Proto: http 하나만 지닌 채 Kratos에 닿는다", func(t *testing.T) {
		send("GET", "/identity/sessions/whoami", http.Header{}, "")
		got := kratos.take()
		t.Logf("Kratos가 받은 요청: %+v", got)
		if len(got) != 1 || !maps.EqualFunc(got[0].header, http.Header{"X-Forwarded-Proto": {"http"}}, slices.Equal) {
			t.Fatalf("Kratos가 받은 요청이 다름: %+v", got)
		}
	})

	t.Run("Hydra로 가는 요청은 헤더를 지우지 않고 넘긴다", func(t *testing.T) {
		send("POST", "/oauth2/token", http.Header{"Cookie": {"c=1"}, "Authorization": {"Basic YTpi"}}, "grant_type=x")
		got := hydra.take()
		t.Logf("Hydra가 받은 요청: %+v", got)
		if len(got) != 1 || got[0].header.Get("Cookie") != "c=1" || got[0].header.Get("Authorization") != "Basic YTpi" {
			t.Fatalf("Hydra가 받은 요청이 다름: %+v", got)
		}
	})

	t.Run("Kratos 응답의 Set-Cookie는 클라이언트에 가지 않는다", func(t *testing.T) {
		resp := do(t, "GET", "/identity/cookie", "", "")
		kratos.take()
		if resp.status != 200 || resp.header.Values("Set-Cookie") != nil {
			t.Fatalf("응답이 다름: %d %v", resp.status, resp.header)
		}
	})

	t.Run("Kratos의 303 응답은 따라가지 않고 Location과 함께 그대로 돌려준다", func(t *testing.T) {
		resp := do(t, "GET", "/identity/redirect", "", "")
		got := kratos.take()
		if resp.status != 303 || resp.header.Get("Location") != "https://app.example.com/login?flow=f1" || len(got) != 1 {
			t.Fatalf("응답 %d %v, Kratos가 받은 요청: %+v", resp.status, resp.header, got)
		}
	})

	t.Run("Kratos가 15초 안에 답하지 않으면 Envoy가 504로 답한다", func(t *testing.T) {
		sent := time.Now()
		resp := do(t, "GET", "/identity/slow", "", "")
		took := time.Since(sent)
		kratos.take()
		t.Logf("응답 %d %s, %s 걸림", resp.status, resp.body, took)
		// Envoy의 타이머는 밀리초 단위로 맞춰 15초보다 1ms쯤 일찍 끝날 수 있어, 15초 앞뒤 1초 안에 답했는지 본다
		if resp.status != 504 || took < 14*time.Second || took > 16*time.Second {
			t.Fatalf("응답 %d, %s 걸림", resp.status, took)
		}
	})

	t.Run("policy 서비스가 요청 헤더에 27초 안에 답하지 않으면 Kratos에 닿지 않고 Envoy가 504로 답한다", func(t *testing.T) {
		sent := time.Now()
		resp := send("GET", "/identity/sessions/whoami", http.Header{"X-Test-Policy-Delay": {(layout.MessageTimeout + time.Second).String()}}, "")
		took := time.Since(sent)
		got := kratos.take()
		t.Logf("응답 %d %s, %s 걸림", resp.status, resp.body, took)
		if resp.err != nil || resp.status != 504 || took < layout.MessageTimeout-time.Second || took > layout.MessageTimeout+time.Second || len(got) != 0 {
			t.Fatalf("응답 %d, %s 걸림, Kratos가 받은 요청 %d개", resp.status, took, len(got))
		}
	})

	t.Run("X-Client-Ip 마지막 값이 같은 POST는 X-Forwarded-For가 달라도 60번까지 Kratos에 닿고 61번째는 Envoy가 429로 답한다", func(t *testing.T) {
		from := http.Header{"X-Client-Ip": {"10.0.0.1, 203.0.113.50"}}
		for i := range 60 {
			from.Set("X-Forwarded-For", "198.51.100."+strconv.Itoa(i))
			if resp := send("POST", "/identity/self-service/login/api", from, ""); resp.err != nil || resp.status != 200 {
				t.Fatalf("%d번째 응답: %+v", i+1, resp)
			}
		}
		resp := send("POST", "/identity/self-service/login/api", http.Header{"X-Client-Ip": {"203.0.113.50"}, "X-Forwarded-For": {"198.51.100.61"}}, "")
		got := kratos.take()
		t.Logf("61번째 응답: %d %v %s", resp.status, resp.header, resp.body)
		// 첫 제출에서 61번째까지 1초가 안 걸리면 남은 시간은 60초 남짓이라 60이나 61이다
		retry := resp.header.Get("Retry-After")
		want := `{"detail":"요청 한도를 초과했습니다. 잠시 후 다시 시도해주세요.","retry_after":` + retry + `}`
		if resp.status != 429 || resp.body != want || resp.contentType != "application/json" || len(got) != 60 ||
			(retry != "60" && retry != "61") || resp.header.Get("X-RateLimit-Limit") != "60" ||
			resp.header.Get("X-RateLimit-Remaining") != "0" || resp.header.Get("X-RateLimit-Reset") != retry {
			t.Fatalf("61번째 응답 %d %v %s, Kratos가 받은 요청 %d개", resp.status, resp.header, resp.body, len(got))
		}
		if other := send("POST", "/identity/self-service/login/api", http.Header{"X-Client-Ip": {"203.0.113.51"}}, ""); other.status != 200 {
			t.Fatalf("다른 IP의 응답: %+v", other)
		}
		if hydraResp := send("POST", "/oauth2/token", from, ""); hydraResp.status != 200 || len(hydra.take()) != 1 {
			t.Fatalf("Hydra로 가는 응답: %+v", hydraResp)
		}
		kratos.take()
	})

	// chunked는 길이를 모르는 본문으로 Transfer-Encoding: chunked 제출을 header와 함께 path로 보낸다
	chunked := func(t *testing.T, path, payload string, header http.Header) reply {
		t.Helper()
		req, err := http.NewRequest("POST", envoyURL+path, io.MultiReader(strings.NewReader(payload)))
		if err != nil {
			t.Fatal(err)
		}
		if header != nil {
			req.Header = header
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		data, _ := io.ReadAll(resp.Body)
		return reply{status: resp.StatusCode, body: string(data)}
	}
	password := func(size int) string {
		return `{"method":"password","identifier":"member@example.com","password":"` + strings.Repeat("p", size) + `"}`
	}

	t.Run("300KB chunked 로그인 제출은 바이트 그대로 Kratos에 닿는다", func(t *testing.T) {
		payload := password(300_000)
		resp := chunked(t, "/identity/self-service/login?flow=a", payload, nil)
		got := kratos.take()
		if resp.status != 200 || len(got) != 1 || got[0].body != payload {
			t.Fatalf("응답 %d, Kratos가 받은 요청 %d개", resp.status, len(got))
		}
	})

	t.Run("2MB chunked 로그인 제출은 Kratos에 닿지 않고 Envoy가 413으로 답한다", func(t *testing.T) {
		resp := chunked(t, "/identity/self-service/login?flow=a", password(2_000_000), nil)
		got := kratos.take()
		t.Logf("응답 %d %s", resp.status, resp.body)
		if resp.status != 413 || len(got) != 0 {
			t.Fatalf("응답 %d, Kratos가 받은 요청 %d개", resp.status, len(got))
		}
	})

	// policy 서비스가 요청 헤더에 늦게 답하는 동안 본문이 버퍼 한도(1 MiB)를 넘게 와도 Envoy는 413으로 끝내고,
	// 한도까지의 본문은 Kratos에 그대로 넘긴다
	late := http.Header{"X-Test-Policy-Delay": {"300ms"}}
	exact := password((1 << 20) - len(password(0)))
	for _, c := range []struct {
		name, payload string
		status        int
	}{
		{"2MB", password(2_000_000), 413},
		{"1 MiB를 1바이트 넘는", exact + " ", 413},
		{"딱 1 MiB인", exact, 200},
	} {
		t.Run("policy 서비스가 요청 헤더에 300ms 늦게 답할 때 "+c.name+" chunked 로그인 제출은 "+strconv.Itoa(c.status)+"으로 끝난다", func(t *testing.T) {
			for i := range 3 {
				resp := chunked(t, "/identity/self-service/login?flow=a", c.payload, late.Clone())
				got := kratos.take()
				reached := len(got) == 1 && got[0].body == c.payload
				if resp.status != c.status || reached != (c.status == 200) {
					t.Fatalf("%d번째 응답 %d, Kratos가 받은 요청 %d개", i+1, resp.status, len(got))
				}
			}
		})
	}

	t.Run("Hydra로 가는 2MB chunked 제출은 본문을 모으지 않고 바이트 그대로 Hydra에 닿는다", func(t *testing.T) {
		payload := password(2_000_000)
		resp := chunked(t, "/oauth2/token", payload, nil)
		got := hydra.take()
		if resp.status != 200 || len(got) != 1 || got[0].body != payload {
			t.Fatalf("응답 %d, Hydra가 받은 요청 %d개", resp.status, len(got))
		}
	})

	t.Run("본문을 보내다 멈춘 제출은 Kratos에 닿지 않고 60초쯤에 Envoy가 408로 답한다", func(t *testing.T) {
		body, writer := io.Pipe()
		defer func() { _ = writer.Close() }()
		go func() { _, _ = writer.Write([]byte(`{"method":"password",`)) }()
		req, err := http.NewRequest("POST", envoyURL+"/identity/self-service/login?flow=a", body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		sent := time.Now()
		resp, err := client.Do(req)
		took := time.Since(sent)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		got := kratos.take()
		t.Logf("응답 %d %s, %s 걸림", resp.StatusCode, data, took)
		// Envoy의 타이머는 밀리초 단위로 맞춰 조금 일찍 끝날 수 있어, 60초 앞뒤 1초 안에 답했는지 본다
		if resp.StatusCode != 408 || took < 59*time.Second || took > 61*time.Second || len(got) != 0 {
			t.Fatalf("응답 %d, %s 걸림, Kratos가 받은 요청 %d개", resp.StatusCode, took, len(got))
		}
	})

	t.Run("최상위 키에 점이 있는 JSON 가입 제출은 Kratos에 닿지 않고 400 invalid_request_body로 거절된다", func(t *testing.T) {
		resp := do(t, "POST", "/identity/self-service/registration?flow=a", "application/json", `{"method":"password","traits.email":"a@example.com"}`)
		got := kratos.take()
		want := `{"error":{"id":"invalid_request_body","code":400,"status":"Bad Request","reason":"요청 본문을 읽을 수 없습니다."}}`
		if resp.status != 400 || resp.body != want || len(got) != 0 {
			t.Fatalf("응답 %+v, Kratos가 받은 요청: %+v", resp, got)
		}
	})

	t.Run("메일 복구 세션의 설정 제출은 whoami를 거쳐 Authorization 없이 Kratos에 닿고 courier를 한 번 부른다", func(t *testing.T) {
		resp := send("POST", "/identity/self-service/settings?flow=a", http.Header{
			"Content-Type": {"application/json"}, "X-Session-Token": {"recovery"}, "Authorization": {"Bearer other"},
		}, `{"method":"password","password":"New-Pass-123"}`)
		got := kratos.take()
		t.Logf("응답 %d, Kratos가 받은 요청: %+v", resp.status, got)
		if resp.status != 200 || len(got) != 2 || got[0].uri != "/sessions/whoami" || got[1].uri != "/self-service/settings?flow=a" ||
			got[1].header.Get("Authorization") != "" || got[1].header.Get("X-Session-Token") != "recovery" {
			t.Fatalf("응답 %d, Kratos가 받은 요청: %+v", resp.status, got)
		}
		if n := mail.count(); n != 1 {
			t.Fatalf("courier 호출 %d번", n)
		}
	})

	t.Run("whoami가 15초 안에 답하지 않으면 설정 제출은 Kratos에 닿지 않고 15초쯤에 502로 답한다", func(t *testing.T) {
		sent := time.Now()
		resp := send("POST", "/identity/self-service/settings?flow=a", http.Header{
			"Content-Type": {"application/json"}, "X-Session-Token": {"slow"},
		}, `{"method":"password","password":"New-Pass-123"}`)
		took := time.Since(sent)
		got := kratos.take()
		t.Logf("응답 %d %s, %s 걸림", resp.status, resp.body, took)
		if resp.status != 502 || resp.body != `{"detail":"Authentication service unavailable"}` || took < 15*time.Second || took > 17*time.Second ||
			len(got) != 1 || got[0].uri != "/sessions/whoami" {
			t.Fatalf("응답 %d %s, %s 걸림, Kratos가 받은 요청: %+v", resp.status, resp.body, took, got)
		}
	})

	for _, flow := range []string{"identity", "big", "huge", "text", "rejected"} {
		want := map[string]string{"identity": "identity-1", "big": "identity-big"}[flow]
		name := map[bool]string{true: "접근 기록 한 줄을 " + want + "로 남긴다", false: "접근 기록을 남기지 않는다"}[want != ""]
		t.Run("Kratos가 "+flow+" 응답으로 답한 로그인 제출은 클라이언트에 같은 바이트가 가고 "+name, func(t *testing.T) {
			access.take()
			resp := send("POST", "/identity/self-service/login?flow="+flow, http.Header{
				"Content-Type": {"application/json"}, "X-Client-Ip": {"203.0.113.77"},
			}, `{"method":"password","identifier":"`+flow+`@example.com","password":"x"}`)
			kratos.take()
			got := access.take()
			t.Logf("응답 %d, 본문 %d바이트, 기록 %q", resp.status, len(resp.body), got)
			if resp.err != nil || resp.body != loginResponses[flow] {
				t.Fatalf("응답 본문이 다름: %d, %d바이트", resp.status, len(resp.body))
			}
			if want == "" && len(got) != 0 ||
				want != "" && (len(got) != 1 || !strings.Contains(got[0], `"identity_id":"`+want+`"`) || !strings.Contains(got[0], `"ip":"203.0.113.77"`)) {
				t.Fatalf("기록: %q", got)
			}
		})
	}

	t.Run("쿼리 문자열에 flow 밖의 키가 있는 로그인 제출은 Kratos에 닿지 않고 400으로 거절된다", func(t *testing.T) {
		resp := do(t, "POST", "/identity/self-service/login?flow=a&identifier=b", "application/json", `{"method":"password"}`)
		t.Logf("응답: %d %s %s", resp.status, resp.contentType, resp.body)
		want := `{"error":{"id":"invalid_request_body","code":400,"status":"Bad Request","reason":"요청 본문을 읽을 수 없습니다."}}`
		if resp.status != 400 || resp.contentType != "application/json" || resp.body != want {
			t.Fatalf("응답이 다름: %+v", resp)
		}
		if got := kratos.take(); len(got) != 0 {
			t.Fatalf("Kratos가 받음: %+v", got)
		}
	})

	t.Run("JSON 소셜 가입 제출은 traits.email을 뺀 본문과 그 길이의 Content-Length로 Kratos에 닿고 courier를 한 번 부른다", func(t *testing.T) {
		resp := do(t, "POST", "/identity/self-service/registration?flow=a", "application/json",
			`{"method":"oidc","provider":"google","traits":{"email":"a@example.com","name":"홍길동"}}`)
		got := kratos.take()
		t.Logf("응답: %d, Kratos가 받은 요청: %+v", resp.status, got)
		want := `{"method":"oidc","provider":"google","traits":{"name":"홍길동"}}`
		if resp.status != 200 || len(got) != 1 || got[0].body != want ||
			got[0].contentLength != strconv.Itoa(len(want)) || got[0].transferEncoding != "" {
			t.Fatalf("Kratos가 받은 요청이 다름: %+v", got)
		}
		if n := mail.count(); n != 1 {
			t.Fatalf("courier 호출 %d번", n)
		}
	})

	t.Run("폼 소셜 로그인 제출은 traits.email을 뺀 본문과 그 길이의 Content-Length로 Kratos에 닿는다", func(t *testing.T) {
		do(t, "POST", "/identity/self-service/login?flow=a", "application/x-www-form-urlencoded", "method=oidc&provider=google&traits.email=a%40example.com")
		got := kratos.take()
		t.Logf("Kratos가 받은 요청: %+v", got)
		want := "method=oidc&provider=google"
		if len(got) != 1 || got[0].body != want || got[0].contentLength != strconv.Itoa(len(want)) {
			t.Fatalf("Kratos가 받은 요청이 다름: %+v", got)
		}
	})

	t.Run("깨진 JSON 소셜 로그인 제출은 Kratos에 닿지 않고 400으로 거절된다", func(t *testing.T) {
		resp := do(t, "POST", "/identity/self-service/login?flow=a", "application/json", `{"method":`)
		if got := kratos.take(); resp.status != 400 || len(got) != 0 {
			t.Fatalf("응답 %d, Kratos가 받은 요청: %+v", resp.status, got)
		}
	})

	t.Run("복구 제출의 응답은 Kratos가 답한 뒤 10초 걸리는 courier 호출이 끝나야 클라이언트에 온다", func(t *testing.T) {
		release := mail.hold()
		done := make(chan reply, 1)
		sent := time.Now()
		go func() {
			done <- doQuietly("POST", "/identity/self-service/recovery?flow=a", "application/x-www-form-urlencoded", "method=code&email=a%40example.com")
		}()
		select {
		case <-mail.calls:
		case <-time.After(5 * time.Second):
			t.Fatal("courier를 부르지 않음")
		}
		calledAt := time.Since(sent)
		if got := kratos.take(); len(got) != 1 || got[0].uri != "/self-service/recovery?flow=a" {
			t.Fatalf("courier를 부를 때 Kratos가 받은 요청: %+v", got)
		}
		select {
		case resp := <-done:
			t.Fatalf("courier가 끝나기 전에 응답이 옴: %+v", resp)
		case <-time.After(10 * time.Second):
		}
		releasedAt := time.Since(sent)
		release()
		resp := <-done
		t.Logf("courier 호출 %s, courier 끝 %s, 응답 도착 %s: %d %s", calledAt, releasedAt, time.Since(sent), resp.status, resp.body)
		if resp.err != nil || resp.status != 200 || resp.body != `{"upstream":true}` {
			t.Fatalf("응답이 다름: %+v", resp)
		}
	})

	guestLogin := `{"method":"password","identifier":"g1@guest.invalid","password":"1234"}`
	t.Run("통과하는 X-Turnstile-Token을 붙인 게스트 handle 로그인은 그 토큰을 siteverify에 보낸 뒤 토큰 헤더 없이 Kratos에 닿는다", func(t *testing.T) {
		resp := send("POST", "/identity/self-service/login?flow=a", http.Header{
			"Content-Type": {"application/json"}, "X-Turnstile-Token": {"accept-1"}, "X-Client-Ip": {"203.0.113.80"},
		}, guestLogin)
		got := kratos.take()
		tokens := turnstile.take()
		t.Logf("응답 %d, siteverify가 받은 토큰 %q, Kratos가 받은 요청: %+v", resp.status, tokens, got)
		if resp.status != 200 || len(tokens) != 1 || tokens[0] != "accept-1" || len(got) != 1 ||
			got[0].uri != "/self-service/login?flow=a" || got[0].header.Get("X-Turnstile-Token") != "" {
			t.Fatalf("응답 %d, siteverify %q, Kratos가 받은 요청: %+v", resp.status, tokens, got)
		}
	})
	t.Run("X-Turnstile-Token 헤더를 두 줄로 보낸 게스트 handle 로그인은 첫 줄의 토큰으로 확인한다", func(t *testing.T) {
		resp := send("POST", "/identity/self-service/login?flow=a", http.Header{
			"Content-Type": {"application/json"}, "X-Turnstile-Token": {"accept-first", "accept-second"}, "X-Client-Ip": {"203.0.113.81"},
		}, guestLogin)
		kratos.take()
		tokens := turnstile.take()
		t.Logf("응답 %d, siteverify가 받은 토큰 %q", resp.status, tokens)
		if resp.status != 200 || len(tokens) != 1 || tokens[0] != "accept-first" {
			t.Fatalf("응답 %d, siteverify %q", resp.status, tokens)
		}
	})
	for _, c := range []struct {
		name  string
		token []string
	}{{"토큰 없이 보낸", nil}, {"통과하지 못하는 토큰을 붙인", []string{"reject-1"}}} {
		t.Run(c.name+" 게스트 handle 로그인은 Kratos에 닿지 않고 403 guest_verification_failed로 답한다", func(t *testing.T) {
			header := http.Header{"Content-Type": {"application/json"}, "X-Client-Ip": {"203.0.113.82"}}
			if c.token != nil {
				header["X-Turnstile-Token"] = c.token
			}
			resp := send("POST", "/identity/self-service/login?flow=a", header, guestLogin)
			got := kratos.take()
			turnstile.take()
			want := `{"error":{"id":"guest_verification_failed","code":403,"status":"Forbidden","reason":"확인을 통과하지 못했습니다. 다시 시도하세요."}}`
			if resp.status != 403 || resp.body != want || resp.contentType != "application/json" || len(got) != 0 {
				t.Fatalf("응답 %+v, Kratos가 받은 요청: %+v", resp, got)
			}
		})
	}
	t.Run("게스트 주소로 보낸 복구 제출은 Kratos에 닿지 않고 400 address_not_accepted로 답하며 courier를 부르지 않는다", func(t *testing.T) {
		mail.count()
		resp := do(t, "POST", "/identity/self-service/recovery?flow=a", "application/x-www-form-urlencoded", "method=code&email=+X%40Guest.Invalid+")
		got := kratos.take()
		want := `{"error":{"id":"address_not_accepted","code":400,"status":"Bad Request","reason":"이 주소로는 인증·복구를 요청할 수 없습니다."}}`
		if resp.status != 400 || resp.body != want || len(got) != 0 || mail.count() != 0 {
			t.Fatalf("응답 %+v, Kratos가 받은 요청: %+v", resp, got)
		}
	})
	t.Run("whoami에 14.5초, siteverify에 4.7초 걸리는 게스트 세션의 profile 제출도 끊기지 않고 Kratos에 닿는다", func(t *testing.T) {
		sent := time.Now()
		resp := send("POST", "/identity/self-service/settings?flow=a", http.Header{
			"Content-Type": {"application/json"}, "X-Session-Token": {"guest-slow"}, "X-Turnstile-Token": {"slow-1"},
		}, `{"method":"profile","traits":{"handle":"g1@guest.invalid","name":"철수"}}`)
		took := time.Since(sent)
		got := kratos.take()
		tokens := turnstile.take()
		t.Logf("응답 %d %s, %s 걸림, siteverify %q, Kratos가 받은 요청: %+v", resp.status, resp.body, took, tokens, got)
		if resp.status != 200 || took < 19*time.Second || len(tokens) != 1 || len(got) != 2 || got[0].uri != "/sessions/whoami" ||
			got[1].uri != "/self-service/settings?flow=a" || got[1].header.Get("X-Turnstile-Token") != "" {
			t.Fatalf("응답 %d, %s 걸림, siteverify %q, Kratos가 받은 요청: %+v", resp.status, took, tokens, got)
		}
		mail.count()
	})

	t.Run("policy 서비스가 멈추면 Envoy는 Kratos로 넘기지 않고 500으로 거절한다", func(t *testing.T) {
		policyServer.Stop()
		resp := do(t, "GET", "/identity/sessions/whoami", "", "")
		got := kratos.take()
		t.Logf("응답: %d %s, Kratos가 받은 요청: %+v", resp.status, resp.body, got)
		if resp.status != 500 || len(got) != 0 {
			t.Fatalf("응답 %d, Kratos가 받은 요청: %+v", resp.status, got)
		}
	})
}

type reply struct {
	status            int
	contentType, body string
	header            http.Header
	err               error
}

// client는 리다이렉트를 따라가지 않는다.
var client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func doQuietly(method, path, contentType, body string) reply {
	header := http.Header{}
	if contentType != "" {
		header.Set("Content-Type", contentType)
	}
	return send(method, path, header, body)
}

// send는 header를 붙여 Envoy로 요청한다.
func send(method, path string, header http.Header, body string) reply {
	req, err := http.NewRequest(method, envoyURL+path, strings.NewReader(body))
	if err != nil {
		return reply{err: err}
	}
	req.Header = header
	resp, err := client.Do(req)
	if err != nil {
		return reply{err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	return reply{resp.StatusCode, resp.Header.Get("Content-Type"), string(data), resp.Header, err}
}

func do(t *testing.T, method, path, contentType, body string) reply {
	t.Helper()
	r := doQuietly(method, path, contentType, body)
	if r.err != nil {
		t.Fatal(r.err)
	}
	return r
}

// waitForEnvoy는 Envoy가 policy 서비스를 거쳐 path에 200으로 답할 때까지 기다린다.
func waitForEnvoy(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if r := doQuietly("GET", path, "", ""); r.err == nil && r.status == 200 {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("Envoy가 준비되지 않음")
}
