//go:build integration

package integration

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	"google.golang.org/grpc"

	"github.com/onprem-hipster-timer/auth/internal/adapter/ratelimit"
	"github.com/onprem-hipster-timer/auth/internal/adapter/turnstile"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/extproc"
	"github.com/onprem-hipster-timer/auth/internal/ory/whoami"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// 로그인 제출의 flow 값마다 기록용 Kratos가 돌려주는 본문 (rejected는 400으로 답한다).
var loginResponses = map[string]string{
	"identity": `{"session_token":"t","session":{"identity":{"id":"identity-1"}}}`,
	"big":      `{"session":{"identity":{"id":"identity-big"}},"padding":"` + strings.Repeat("p", 300_000) + `"}`,
	"huge":     `{"session":{"identity":{"id":"identity-huge"}},"padding":"` + strings.Repeat("p", 3_000_000) + `"}`,
	"text":     "not json",
	"rejected": `{"session":{"identity":{"id":"identity-rejected"}}}`,
}

// received는 기록용 서버가 받은 요청이다.
type received struct {
	method, uri, contentLength, transferEncoding, body string
	host                                               string
	header                                             http.Header
}

// upstream은 기록용 Kratos·Hydra·승인 서비스다. Envoy의 상태 검사 요청(User-Agent: Envoy/HC)은 기록하지 않고, unhealthy를 켜면
// layout.UpstreamHealthPath에 503으로 응답한다.
type upstream struct {
	mu        sync.Mutex
	requests  []received
	unhealthy atomic.Bool
}

func (u *upstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == layout.UpstreamHealthPath && u.unhealthy.Load() {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if r.UserAgent() == "Envoy/HC" {
		return
	}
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
			_, _ = w.Write([]byte(`{"identity":{"id":"guest-1","schema_id":"guest","traits":{"handle":"g1@guest.invalid","name":"민수"}},"authentication_methods":[{"method":"password"}]}`))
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

// serve는 127.0.0.1:port에서 handler로 답하는 HTTP 서버를 띄우고 반환한다. 테스트가 끝나면 닫는다.
func serve(t *testing.T, port int, handler http.Handler) *http.Server {
	t.Helper()
	server := &http.Server{Handler: handler}
	lis := listen(t, port)
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(func() { _ = server.Close() })
	return server
}

// policyEnv는 TestEnvoyWithPolicy로 시작하는 테스트가 띄우는 기록용 Kratos·Hydra·승인 서비스·siteverify·courier·접근 기록과
// policy 서비스다.
type policyEnv struct {
	kratos, hydra, consent                   *upstream
	kratosServer, hydraServer, consentServer *http.Server
	mail                                     *courier
	access                                   *lines
	turnstile                                *siteverify
	policy                                   *extproc.Server
	policyServer                             *grpc.Server
	// processStreams는 policy 서비스가 받은 ext_proc 스트림 수다
	processStreams atomic.Int64
}

// startPolicy는 Kratos·Hydra·승인 서비스 자리에 기록용 서버를 띄우고 게스트 규칙을 켠 policy 서비스를 띄운 뒤, Envoy가 policy
// 서비스를 거쳐 답할 때까지 기다린다. 테스트가 끝나면 모두 닫는다.
func startPolicy(t *testing.T) *policyEnv {
	t.Helper()
	env := &policyEnv{kratos: &upstream{}, hydra: &upstream{}, consent: &upstream{}, mail: newCourier(), access: &lines{}}
	env.kratosServer = serve(t, layout.KratosPort, env.kratos)
	env.hydraServer = serve(t, layout.HydraPort, env.hydra)
	env.consentServer = serve(t, layout.ConsentPort, env.consent)

	sv, verifyURL := newSiteverify(t)
	env.turnstile = sv
	env.policy = &extproc.Server{
		Courier:        env.mail,
		Rules:          policyRules(verifyURL),
		AccessLog:      env.access,
		ClientIPHeader: "x-client-ip",
	}
	env.servePolicy(t)

	waitForEnvoy(t, "/identity/health/ready")
	env.kratos.take()
	return env
}

// policyRules는 통합 테스트의 policy 서비스가 쓰는 규칙이다. 제출은 기본 한도로 세고, 세션은 layout.KratosPort의 Kratos에서
// 찾고, 게스트 규칙의 토큰은 verifyURL의 siteverify로 확인한다.
func policyRules(verifyURL string) policy.Rules {
	return policy.Rules{
		Counter:  ratelimit.NewMemoryStore(),
		Limits:   policy.DefaultLimits,
		Sessions: whoami.New("http://127.0.0.1:" + strconv.Itoa(layout.KratosPort)),
		Guest:    &policy.Guest{SchemaID: "guest", Turnstile: turnstile.New(verifyURL, "integration-secret")},
	}
}

// servePolicy는 env.policy로 policy 서비스를 띄운다. 테스트가 끝나면 멈춘다.
func (env *policyEnv) servePolicy(t *testing.T) {
	t.Helper()
	env.policyServer = extproc.NewGRPCServer(env.policy, grpc.ChainStreamInterceptor(env.countProcessStreams, delayHeadersAnswer))
	lis := listen(t, layout.PolicyPort)
	go func() { _ = env.policyServer.Serve(lis) }()
	t.Cleanup(env.policyServer.Stop)
}

func (env *policyEnv) countProcessStreams(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	if info.FullMethod == extprocv3.ExternalProcessor_Process_FullMethodName {
		env.processStreams.Add(1)
	}
	return handler(srv, ss)
}
