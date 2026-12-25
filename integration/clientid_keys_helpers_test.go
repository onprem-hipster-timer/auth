//go:build integration

package integration

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// 키 서버의 이름과 포트(compose.features.override.yaml). keysHost, otherKeysHost는 keys-relay를 거쳐 오고, refusedKeysHost는
// Smokescreen이 연결하지 않는 주소로 풀린다. resolverOnlyHost는 네트워크의 이름 풀이에 없고 인증서에만 있다.
const (
	keysHost        = "keys.example.com"
	otherKeysHost   = "other-keys.example.com"
	refusedKeysHost = "refused-keys.example.com"
	keysPort        = 9443

	resolverOnlyHost = "resolver-only.example.com"
)

// keysServer는 client_id 주소의 문서와 private_key_jwt 클라이언트의 키를 주는 https 서버다. 받은 TCP 연결 수와 열려 있는 수, 요청("호스트 메서드 주소")을 센다.
type keysServer struct {
	mu          sync.Mutex
	conns, open int
	requests    []string
	header      http.Header // 마지막 요청의 헤더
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
	s.header = r.Header.Clone()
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

// delay는 path의 요청에 d를 기다린 뒤 지금의 응답으로 답하게 한다.
func (s *keysServer) delay(path string, d time.Duration) {
	s.mu.Lock()
	next := s.handlers[path]
	s.mu.Unlock()
	s.handle(path, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(d)
		next(w, r)
	})
}

// compress는 path의 요청에 지금의 응답 본문을 gzip으로 압축해 답하게 한다.
func (s *keysServer) compress(t *testing.T, path string) {
	t.Helper()
	s.mu.Lock()
	next := s.handlers[path]
	s.mu.Unlock()
	plain := httptest.NewRecorder()
	next(plain, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody))
	var body bytes.Buffer
	z := gzip.NewWriter(&body)
	_, err := z.Write(plain.Body.Bytes())
	require.NoError(t, err)
	require.NoError(t, z.Close())
	s.handle(path, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", plain.Header().Get("Content-Type"))
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(body.Bytes())
	})
}

// lastHeader는 마지막 요청의 헤더다.
func (s *keysServer) lastHeader() http.Header {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.header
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

// document는 path의 요청에 host의 그 경로를 client_id로 하는 문서로 답하게 하고 그 클라이언트를 돌려준다. extra는 문서에 더하는 JSON
// 필드이고 앞에 쉼표가 있다.
func (s *keysServer) document(host, path, extra string) *metadataClient {
	c := &metadataClient{id: "https://" + host + path, host: host, extra: extra}
	s.handle(path, func(w http.ResponseWriter, _ *http.Request) {
		c.requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"client_id":"` + c.id + `","grant_types":["authorization_code","refresh_token"],"redirect_uris":["` +
			metadataCallback + `"]` + extra + "}"))
	})
	return c
}

// newKeysClient는 jwks_uri가 https://<host><target>인 private_key_jwt 클라이언트의 문서 서버와, 그 문서를 읽는 policy 서비스를 띄운다.
func newKeysClient(t *testing.T, name, host, target string) *metadataClient {
	t.Helper()
	c := newMetadataClient(t, name+".example.com", metadataCallback)
	c.extra = keysField("https://" + host + target)
	startClientIDPolicy(t, c)
	return c
}

// keysField는 키를 jwksURI에 둔 private_key_jwt 문서의 필드다.
func keysField(jwksURI string) string {
	return `,"token_endpoint_auth_method":"private_key_jwt","token_endpoint_auth_signing_alg":"ES256","jwks_uri":"` + jwksURI + `"`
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
