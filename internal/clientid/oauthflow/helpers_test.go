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

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientidtest"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

const (
	docHost = "client.example.com"
	docURL  = "https://" + docHost + "/oauth/client.json"
)

// document는 redirectURIs를 담은 문서다.
func document(redirectURIs ...string) string {
	uris, _ := json.Marshal(redirectURIs)
	return `{"client_id":"` + docURL + `","client_name":"예시 앱","grant_types":["authorization_code","refresh_token"],` +
		`"redirect_uris":` + string(uris) + `}`
}

// answer는 docServer가 답할 상태, 본문, Cache-Control과 그렇게 답한 요청 수다.
type answer struct {
	status             int
	body, cacheControl string
	requests           int
}

// docServer는 문서 자리의 TLS 서버다. 호스트가 keysHost인 요청에는 keys로, 그 밖에는 doc으로 답한다.
type docServer struct {
	*httptest.Server
	mu        sync.Mutex
	doc, keys answer
	// hold가 있으면 요청을 받아 arrived에 알리고 hold가 닫힐 때까지 답하지 않는다. 서버가 요청을 받기 전에 정한다
	arrived, hold chan struct{}
}

func (d *docServer) set(status int, body, cacheControl string) {
	d.change(&d.doc, status, body, cacheControl)
}

// setKeys는 keysHost가 답할 것을 정한다.
func (d *docServer) setKeys(status int, body, cacheControl string) {
	d.change(&d.keys, status, body, cacheControl)
}

func (d *docServer) change(a *answer, status int, body, cacheControl string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	a.status, a.body, a.cacheControl = status, body, cacheControl
}

func (d *docServer) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.doc.requests
}

func (d *docServer) keysCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.keys.requests
}

func (d *docServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if d.hold != nil {
		d.arrived <- struct{}{}
		<-d.hold
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	a := &d.doc
	if r.Host == keysHost {
		a = &d.keys
	}
	a.requests++
	w.Header().Set("Content-Type", "application/json")
	if a.cacheControl != "" {
		w.Header().Set("Cache-Control", a.cacheControl)
	}
	w.WriteHeader(a.status)
	_, _ = io.WriteString(w, a.body)
}

// hydraAdmin은 Hydra 관리 API의 클라이언트 경로 자리다. 클라이언트를 id마다 JSON 객체로 두고, 받은 요청을 "메서드 id"로 적는다.
type hydraAdmin struct {
	mu       sync.Mutex
	clients  map[string]map[string]any
	calls    []string
	failWith int
}

func (h *hydraAdmin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	id, _ := url.PathUnescape(strings.TrimPrefix(r.URL.EscapedPath(), "/admin/clients/"))
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	if r.Method == http.MethodPost {
		id, _ = body["client_id"].(string)
	}
	h.calls = append(h.calls, r.Method+" "+id)
	_, exists := h.clients[id]
	switch {
	case h.failWith != 0:
		w.WriteHeader(h.failWith)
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
	return newEnvWith(t, nil, clientconfig.Default(), redirectURIs...)
}

// newEnvWith는 newEnv와 같되 Service의 문서 설정을 edit로 고치고 설정은 settings다. edit가 nil이면 고치지 않는다.
func newEnvWith(t *testing.T, edit func(*clientid.Options), settings clientconfig.Settings, redirectURIs ...string) *env {
	t.Helper()
	e := &env{doc: &docServer{}, hydra: &hydraAdmin{clients: map[string]map[string]any{}}}
	e.doc.set(200, document(redirectURIs...), "max-age=300")
	e.doc.Server = httptest.NewTLSServer(e.doc)
	t.Cleanup(e.doc.Close)
	admin := httptest.NewServer(e.hydra)
	t.Cleanup(admin.Close)
	e.admin = admin.URL
	opts := clientidtest.Options(t, e.doc.Server, docHost, keysHost)
	if edit != nil {
		edit(&opts)
	}
	e.service = oauthflow.New(opts, admin.URL, settings)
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
