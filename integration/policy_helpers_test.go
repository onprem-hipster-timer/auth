//go:build integration

package integration

import (
	"context"
	"net/http"
	"strconv"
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
	return startPolicyWithClientIPHeader(t, "x-client-ip")
}

// startPolicyWithClientIPHeader는 클라이언트 주소 헤더를 name으로 둔 startPolicy다. name이 비어 있으면 policy 서비스는 Envoy에
// 연결한 쪽 주소를 쓴다.
func startPolicyWithClientIPHeader(t *testing.T, name string) *policyEnv {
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
		ClientIPHeader: name,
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
