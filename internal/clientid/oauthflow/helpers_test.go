package oauthflow_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientidtest"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

const (
	docHost = "client.example.com"
	docURL  = "https://" + docHost + "/oauth/client.json"
	// keysHost는 문서의 jwks_uri가 가리키는 호스트다.
	keysHost = "keys.example.com"
)

// document는 redirectURIs를 담은 문서다.
func document(redirectURIs ...string) string {
	uris, _ := json.Marshal(redirectURIs)
	return `{"client_id":"` + docURL + `","client_name":"예시 앱","grant_types":["authorization_code","refresh_token"],` +
		`"redirect_uris":` + string(uris) + `}`
}

// docServer는 문서 자리의 TLS 서버다. 답할 상태, 본문, Cache-Control을 바꿀 수 있고 받은 요청 수를 센다.
type docServer struct {
	*httptest.Server
	mu                 sync.Mutex
	status             int
	body, cacheControl string
	requests           int
	// hold가 있으면 요청을 받아 arrived에 알리고 hold가 닫힐 때까지 답하지 않는다. 서버가 요청을 받기 전에 정한다
	arrived, hold chan struct{}
}

func (d *docServer) set(status int, body, cacheControl string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.status, d.body, d.cacheControl = status, body, cacheControl
}

func (d *docServer) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.requests
}

func (d *docServer) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	if d.hold != nil {
		d.arrived <- struct{}{}
		<-d.hold
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.requests++
	w.Header().Set("Content-Type", "application/json")
	if d.cacheControl != "" {
		w.Header().Set("Cache-Control", d.cacheControl)
	}
	w.WriteHeader(d.status)
	_, _ = io.WriteString(w, d.body)
}

// hydraAdmin은 Hydra 관리 API의 클라이언트 경로 자리다. 클라이언트를 id마다 JSON 객체로 두고, 받은 요청을 "메서드 id"로 적는다.
type hydraAdmin struct {
	mu       sync.Mutex
	clients  map[string]map[string]any
	calls    []string
	failWith int
	// rejectWrites이면 클라이언트를 만들거나 바꾸는 요청에 400으로 답한다
	rejectWrites bool
	failDelete   bool
	// hold가 있으면 요청을 받아 arrived에 알리고 hold가 닫힐 때까지 답하지 않는다. 서버가 요청을 받기 전에 정한다
	arrived, hold chan struct{}
}

func (h *hydraAdmin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.hold != nil {
		h.arrived <- struct{}{}
		<-h.hold
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	id, _ := url.PathUnescape(strings.TrimPrefix(r.URL.EscapedPath(), "/admin/clients/"))
	var body map[string]any
	var patch []map[string]any
	if r.Method == http.MethodPatch {
		_ = json.NewDecoder(r.Body).Decode(&patch)
	} else {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	if r.Method == http.MethodPost {
		id, _ = body["client_id"].(string)
	}
	h.calls = append(h.calls, r.Method+" "+id)
	_, exists := h.clients[id]
	switch {
	case h.failWith != 0:
		w.WriteHeader(h.failWith)
	case h.rejectWrites && r.Method != http.MethodGet && r.Method != http.MethodDelete:
		w.WriteHeader(http.StatusBadRequest)
	case r.Method == http.MethodPatch && exists && len(patch) == 1 && patch[0]["path"] == "/metadata":
		h.clients[id]["metadata"] = patch[0]["value"]
		w.WriteHeader(http.StatusOK)
	case r.Method == http.MethodDelete && h.failDelete:
		w.WriteHeader(http.StatusServiceUnavailable)
	case r.Method == http.MethodDelete && exists:
		delete(h.clients, id)
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodGet && exists:
		_ = json.NewEncoder(w).Encode(h.clients[id])
	case r.Method == http.MethodPost && !exists, r.Method == http.MethodPut && exists:
		h.clients[id] = body
		w.WriteHeader(http.StatusCreated)
	case r.Method == http.MethodPost:
		w.WriteHeader(http.StatusConflict)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// took는 지금까지 받은 요청을 돌려주고 비운다.
func (h *hydraAdmin) took() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	calls := h.calls
	h.calls = nil
	return calls
}

func (h *hydraAdmin) stored() map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.clients[docURL]
}

// env는 문서 서버, Hydra 관리 API 자리, 그 둘을 쓰는 Service다.
type env struct {
	doc     *docServer
	hydra   *hydraAdmin
	service *oauthflow.Service
	admin   string // hydra의 주소
}

// newEnv는 redirectURIs를 담은 문서를 max-age 300으로 답하는 문서 서버와 빈 Hydra로 Service를 띄운다.
func newEnv(t *testing.T, redirectURIs ...string) *env {
	t.Helper()
	return newEnvWith(t, clientconfig.Default(), redirectURIs...)
}

// newEnvWith는 newEnv와 같되 Service의 설정이 settings다.
func newEnvWith(t *testing.T, settings clientconfig.Settings, redirectURIs ...string) *env {
	t.Helper()
	e := &env{doc: &docServer{}, hydra: &hydraAdmin{clients: map[string]map[string]any{}}}
	e.doc.set(200, document(redirectURIs...), "max-age=300")
	e.doc.Server = httptest.NewTLSServer(e.doc)
	t.Cleanup(e.doc.Close)
	admin := httptest.NewServer(e.hydra)
	t.Cleanup(admin.Close)
	e.admin = admin.URL
	e.service = oauthflow.New(clientidtest.Listener(t, e.doc.Server, docHost), admin.URL, settings)
	return e
}

// authPath는 docURL 클라이언트가 redirectURI로 보내는 인가 요청의 :path다. extra는 더할 쿼리 매개변수의 이름, 값 쌍이다.
func authPath(redirectURI string, extra ...string) string {
	q := url.Values{"client_id": {docURL}, "response_type": {"code"}, "redirect_uri": {redirectURI}, "state": {"s"}}
	for i := 0; i+1 < len(extra); i += 2 {
		q.Add(extra[i], extra[i+1])
	}
	return "/oauth2/auth?" + q.Encode()
}

const tokenFormType = "application/x-www-form-urlencoded"

func forwarded(t *testing.T, s *oauthflow.Service, body []byte) []byte {
	t.Helper()
	out, err := s.Token(t.Context(), tokenFormType, "", body)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
