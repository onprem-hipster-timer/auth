//go:build integration

package integration

import (
	"crypto/rand"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// 키 서버의 이름과 포트(compose.features.override.yaml). keysHost, otherKeysHost는 keys-relay를 거쳐 오고, refusedKeysHost는
// Smokescreen이 연결하지 않는 주소로 풀린다.
const (
	keysHost        = "keys.example.com"
	otherKeysHost   = "other-keys.example.com"
	refusedKeysHost = "refused-keys.example.com"
	keysPort        = 9443
)

// keysServer는 private_key_jwt 클라이언트의 키를 주는 https 서버다. 받은 TCP 연결 수와 열려 있는 수, 요청("호스트 메서드 주소")을 센다.
type keysServer struct {
	mu          sync.Mutex
	conns, open int
	requests    []string
	handlers    map[string]http.HandlerFunc
}

// startKeysServer는 keysPort의 모든 주소에서 받는 키 서버를 띄운다. 테스트가 끝나면 닫는다.
func startKeysServer(t *testing.T) *keysServer {
	t.Helper()
	s := &keysServer{handlers: map[string]http.HandlerFunc{}}
	var lc net.ListenConfig
	lis, err := lc.Listen(t.Context(), "tcp", ":"+strconv.Itoa(keysPort))
	require.NoError(t, err)
	server := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second,
		ConnState: func(_ net.Conn, state http.ConnState) {
			s.mu.Lock()
			defer s.mu.Unlock()
			switch state {
			case http.StateNew:
				s.conns++
				s.open++
			case http.StateClosed, http.StateHijacked:
				s.open--
			}
		}}
	go func() { _ = server.ServeTLS(lis, "/keys-certs/server.crt", "/keys-certs/server.key") }()
	t.Cleanup(func() { _ = server.Close() })
	return s
}

func (s *keysServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.requests = append(s.requests, r.Host+" "+r.Method+" "+r.RequestURI)
	handler := s.handlers[r.URL.Path]
	s.mu.Unlock()
	if handler == nil {
		http.NotFound(w, r)
		return
	}
	handler(w, r)
}

// handle은 path의 요청에 handler로 답하게 한다.
func (s *keysServer) handle(path string, handler http.HandlerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handlers[path] = handler
}

// publish는 path의 요청에 key의 공개 키와 padding바이트를 채운 필드를 담은 키 집합으로 답하게 한다.
func (s *keysServer) publish(t *testing.T, path string, key *signer, padding int) {
	t.Helper()
	var set map[string]any
	require.NoError(t, json.Unmarshal(key.jwks(), &set))
	set["padding"] = strings.Repeat("a", padding)
	body, err := json.Marshal(set)
	require.NoError(t, err)
	s.handle(path, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/jwk-set+json")
		_, _ = w.Write(body)
	})
}

// took은 지금까지의 TCP 연결 수와 요청을 돌려주고 비운다.
func (s *keysServer) took() (conns int, requests []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	conns, requests = s.conns, s.requests
	s.conns, s.requests = 0, nil
	return conns, requests
}

// opened는 지금 열려 있는 TCP 연결 수다.
func (s *keysServer) opened() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.open
}

// newKeysClient는 jwks_uri가 https://<host><target>인 private_key_jwt 클라이언트의 문서 서버와, 그 문서를 읽는 policy 서비스를 띄운다.
func newKeysClient(t *testing.T, name, host, target string) *metadataClient {
	t.Helper()
	c := newMetadataClient(t, name+".example.com", metadataCallback)
	uri, err := url.Parse("https://" + host + target)
	require.NoError(t, err)
	c.keysHost = uri.Hostname()
	c.extra = `,"token_endpoint_auth_method":"private_key_jwt","token_endpoint_auth_signing_alg":"ES256","jwks_uri":"` + uri.String() + `"`
	startClientIDPolicy(t, c)
	return c
}

// signed는 form에 key로 서명한 c의 client_assertion을 더한다.
func (c *metadataClient) signed(t *testing.T, key *signer, form url.Values) url.Values {
	t.Helper()
	form.Set("client_assertion_type", "urn:ietf:params:oauth:client-assertion-type:jwt-bearer")
	form.Set("client_assertion", key.token(t, map[string]any{
		"iss": c.id, "sub": c.id, "aud": testIssuer + "oauth2/token", "jti": rand.Text(),
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
	}))
	return form
}

// redeem은 subject의 새 인가 코드를 key로 서명한 토큰 요청으로 바꾼 응답이다.
func (c *metadataClient) redeem(t *testing.T, subject string, key *signer) reply {
	t.Helper()
	a := newMetadataAuthorization(t, c.id, metadataCallback)
	code := codeOf(t, a.location(t, newBrowser(t), subject), metadataCallback)
	return tokenRequest(t, c.signed(t, key, a.tokenForm(code)))
}
