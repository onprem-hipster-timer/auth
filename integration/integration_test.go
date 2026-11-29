//go:build integration

// Envoy 이미지와 deploy/envoy.json으로 policy 서비스를 거치는 요청을 확인한다.
// Envoy와 같은 네트워크 네임스페이스에서 돌아야 한다(integration/compose.yaml에 실행 명령이 있다).
//
// 테스트가 policy 서비스(127.0.0.1:9000)를 띄우고 127.0.0.1:8080의 Envoy로 요청한다. TestEnvoyWithPolicy는 Kratos·Hydra 자리에
// 기록용 서버(127.0.0.1:4433, 127.0.0.1:4444)를 띄우고, TestEnvoyWithKratos는 127.0.0.1:4433의 Kratos 이미지로 요청한다.
package integration

import (
	"context"
	"io"
	"net"
	"net/http"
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

// received는 기록용 서버가 받은 요청이다
type received struct {
	method, uri, contentLength, transferEncoding, body string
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
	})
	u.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"upstream":true}`))
}

// take는 지금까지 받은 요청을 돌려주고 비운다
func (u *upstream) take() []received {
	u.mu.Lock()
	defer u.mu.Unlock()
	got := u.requests
	u.requests = nil
	return got
}

// courier는 부를 때마다 calls로 알리고, hold로 막아 두면 풀릴 때까지 돌아오지 않는다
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

// hold는 다음 호출부터 막아 두고, 푸는 함수를 돌려준다
func (c *courier) hold() (release func()) {
	gate := make(chan struct{})
	c.mu.Lock()
	c.gate = gate
	c.mu.Unlock()
	return func() { close(gate) }
}

// count는 지금까지의 호출 수를 돌려주고 비운다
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
	go kratosServer.Serve(listen(t, layout.KratosPort))
	t.Cleanup(func() { kratosServer.Close() })

	hydra := &upstream{}
	hydraServer := &http.Server{Handler: hydra}
	go hydraServer.Serve(listen(t, layout.HydraPort))
	t.Cleanup(func() { hydraServer.Close() })

	mail := newCourier()
	policyServer := grpc.NewServer()
	extprocv3.RegisterExternalProcessorServer(policyServer, &policy.Server{Courier: mail})
	go policyServer.Serve(listen(t, layout.PolicyPort))
	t.Cleanup(policyServer.Stop)

	waitForEnvoy(t)
	kratos.take()

	routes := []struct {
		path    string
		toHydra bool
	}{
		{"/oauth2/token", true},
		{"/.well-known/jwks.json", true},
		{"/userinfo", true},
		{"/userinfox", false},
		{"/sessions/whoami", false},
	}
	for _, r := range routes {
		name := map[bool]string{true: "Hydra에만", false: "Kratos에만"}[r.toHydra]
		t.Run(r.path+" GET은 "+name+" 닿는다", func(t *testing.T) {
			do(t, "GET", r.path, "", "")
			atHydra, atKratos := hydra.take(), kratos.take()
			t.Logf("Hydra가 받은 요청: %+v, Kratos가 받은 요청: %+v", atHydra, atKratos)
			reached, missed := atKratos, atHydra
			if r.toHydra {
				reached, missed = atHydra, atKratos
			}
			if len(reached) != 1 || reached[0].uri != r.path || len(missed) != 0 {
				t.Fatalf("Hydra가 받은 요청: %+v, Kratos가 받은 요청: %+v", atHydra, atKratos)
			}
		})
	}

	t.Run("쿼리 문자열에 flow 밖의 키가 있는 로그인 제출은 Kratos에 닿지 않고 400으로 거절된다", func(t *testing.T) {
		resp := do(t, "POST", "/self-service/login?flow=a&identifier=b", "application/json", `{"method":"password"}`)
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
		resp := do(t, "POST", "/self-service/registration?flow=a", "application/json",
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
		do(t, "POST", "/self-service/login?flow=a", "application/x-www-form-urlencoded", "method=oidc&provider=google&traits.email=a%40example.com")
		got := kratos.take()
		t.Logf("Kratos가 받은 요청: %+v", got)
		want := "method=oidc&provider=google"
		if len(got) != 1 || got[0].body != want || got[0].contentLength != strconv.Itoa(len(want)) {
			t.Fatalf("Kratos가 받은 요청이 다름: %+v", got)
		}
	})

	t.Run("깨진 JSON 소셜 로그인 제출은 Kratos에 닿지 않고 400으로 거절된다", func(t *testing.T) {
		resp := do(t, "POST", "/self-service/login?flow=a", "application/json", `{"method":`)
		if got := kratos.take(); resp.status != 400 || len(got) != 0 {
			t.Fatalf("응답 %d, Kratos가 받은 요청: %+v", resp.status, got)
		}
	})

	t.Run("복구 제출의 응답은 Kratos가 답한 뒤 10초 걸리는 courier 호출이 끝나야 클라이언트에 온다", func(t *testing.T) {
		release := mail.hold()
		done := make(chan reply, 1)
		sent := time.Now()
		go func() {
			done <- doQuietly("POST", "/self-service/recovery?flow=a", "application/x-www-form-urlencoded", "method=code&email=a%40example.com")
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

	t.Run("policy 서비스가 멈추면 Envoy는 Kratos로 넘기지 않고 500으로 거절한다", func(t *testing.T) {
		policyServer.Stop()
		resp := do(t, "GET", "/sessions/whoami", "", "")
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

// client는 리다이렉트를 따라가지 않는다
var client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func doQuietly(method, path, contentType, body string) reply {
	header := http.Header{}
	if contentType != "" {
		header.Set("Content-Type", contentType)
	}
	return send(method, path, header, body)
}

// send는 header를 붙여 Envoy로 요청한다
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
	defer resp.Body.Close()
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

// waitForEnvoy는 Envoy가 policy 서비스를 거쳐 Kratos로 넘길 때까지 기다린다
func waitForEnvoy(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if r := doQuietly("GET", "/health/ready", "", ""); r.err == nil && r.status == 200 {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("Envoy가 준비되지 않음")
}
