//go:build integration

// Envoy 이미지와 deploy/envoy.json으로 policy 서비스를 거치는 요청을 확인한다.
// Envoy와 같은 네트워크 네임스페이스에서 돌아야 한다(integration/compose.yaml에 실행 명령이 있다).
//
// 테스트가 policy 서비스(127.0.0.1:9000)를 띄우고 127.0.0.1:8080의 Envoy로 요청한다. TestEnvoyWithPolicy로 시작하는 테스트는
// Kratos·Hydra 자리에 기록용 서버(127.0.0.1:4433, 127.0.0.1:4444)를 띄우고, TestEnvoyWithKratos로 시작하는 테스트는
// 127.0.0.1:4433의 Kratos 이미지로 요청한다. 두 테스트 모두 게스트 규칙을 켜고 Turnstile siteverify 자리에 기록용 서버
// (127.0.0.1의 빈 포트)를 띄운다. 서버는 테스트마다 새로 띄우고 테스트가 끝나면 닫는다.
package integration

import (
	"hash/fnv"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

var envoyURL = "http://127.0.0.1:" + strconv.Itoa(layout.ListenPort)

// testIssuer는 policy 서비스가 인가 응답에 더하는 iss다. test.env의 AUTH_PUBLIC_URL(envoyURL) 뒤에 /를 붙인 Hydra의 issuer와 같다.
var testIssuer = envoyURL + "/"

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

func listen(t *testing.T, port int) net.Listener {
	t.Helper()
	var lc net.ListenConfig
	lis, err := lc.Listen(t.Context(), "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	require.NoError(t, err)
	return lis
}

type reply struct {
	status            int
	contentType, body string
	header            http.Header
	err               error
}

// client는 리다이렉트를 따라가지 않는다.
var client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func doQuietly(t *testing.T, method, path, contentType, body string) reply {
	header := http.Header{}
	if contentType != "" {
		header.Set("Content-Type", contentType)
	}
	return send(t, method, path, header, body)
}

// originHeader는 ORIGIN_HEADER_NAME을 설정한 실행(compose.features.yaml)에서 send가 모든 요청에 붙이는 헤더다.
var originHeader = envvar.OriginHeaderName.Value()

// send는 header를 붙여 t의 컨텍스트로 Envoy에 요청한다. originHeader가 있고 header에 그 헤더가 없으면
// ORIGIN_HEADER_VALUE 값으로 붙이고, header에 X-Forwarded-For 키가 없으면 testAddress로 붙인다.
func send(t *testing.T, method, path string, header http.Header, body string) reply {
	header = withTestAddress(t, header)
	if originHeader != "" && header.Values(originHeader) == nil {
		header.Set(originHeader, envvar.OriginHeaderValue.Value())
	}
	return sendRaw(t, method, path, header, body)
}

// withTestAddress는 header의 복사본이다. X-Forwarded-For 키가 없으면 testAddress(t) 하나를 넣는다. 테스트가 X-Forwarded-For에
// 주소를 덧붙이는 앞단 프록시 자리이고(test.env의 TRUSTED_PROXY_HOPS=1), Envoy는 맨 오른쪽 항목을 클라이언트 주소로 쓴다. 키가 있고
// 값이 없으면 헤더를 보내지 않아 Envoy에 연결한 쪽 주소(127.0.0.1)로 센다. 그 주소의 POST는 TestEnvoyWithPolicyRateLimitPeerAddress가 한도까지 쓰므로,
// 연결한 쪽 주소를 확인하는 테스트만 그 주소로 보낸다.
func withTestAddress(t *testing.T, header http.Header) http.Header {
	header = header.Clone()
	if header == nil {
		header = http.Header{}
	}
	if _, ok := header["X-Forwarded-For"]; !ok {
		header.Set("X-Forwarded-For", testAddress(t))
	}
	return header
}

// testAddress는 최상위 테스트마다 다른 클라이언트 주소다. Envoy의 요청 제한은 통합 테스트 실행 내내 주소마다 세므로, 테스트끼리
// 같은 주소를 나누지 않게 한다.
func testAddress(t *testing.T) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.SplitN(t.Name(), "/", 2)[0]))
	n := h.Sum32()
	return "10." + strconv.Itoa(int(n>>16&255)) + "." + strconv.Itoa(int(n>>8&255)) + "." + strconv.Itoa(int(n&255))
}

// sendRaw는 header만 붙여 t의 컨텍스트로 Envoy에 요청한다.
func sendRaw(t *testing.T, method, path string, header http.Header, body string) reply {
	req, err := http.NewRequestWithContext(t.Context(), method, envoyURL+path, strings.NewReader(body))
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
	r := doQuietly(t, method, path, contentType, body)
	require.NoError(t, r.err)
	return r
}

// waitForHydra는 Envoy가 policy 서비스를 거치지 않고 Hydra로 전달하는 GET /.well-known/jwks.json에 200으로 답할 때까지
// 기다린다.
func waitForHydra(t *testing.T) {
	t.Helper()
	waitForEnvoy(t, "/.well-known/jwks.json")
}

// waitForEnvoy는 Envoy가 policy 서비스를 거쳐 path에 200으로 답할 때까지 기다린다.
func waitForEnvoy(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if r := doQuietly(t, "GET", path, "", ""); r.err == nil && r.status == 200 {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	require.Fail(t, "Envoy가 준비되지 않음")
}
