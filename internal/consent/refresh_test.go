package consent_test

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/consent"
)

// fakeKratos는 Kratos 관리 API의 identity 조회 자리의 서버다. identities에 없는 id에는 404로 답한다.
type fakeKratos struct {
	mu         sync.Mutex
	identities map[string]string // identity id → identity 본문
	status     int               // 0이 아니면 모든 조회에 이 상태로 답한다
	delay      time.Duration     // 답하기 전에 기다리는 시간
	paths      []string          // 받은 요청의 경로(EscapedPath)
}

func (f *fakeKratos) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.paths = append(f.paths, r.Method+" "+r.URL.EscapedPath())
	body, ok := f.identities[strings.TrimPrefix(r.URL.Path, "/admin/identities/")]
	status, delay := f.status, f.delay
	f.mu.Unlock()
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	switch {
	case status != 0:
		w.WriteHeader(status)
	case !ok || !strings.HasPrefix(r.URL.Path, "/admin/identities/"):
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":{"code":404,"status":"Not Found"}}`)
	default:
		_, _ = io.WriteString(w, body)
	}
}

func (f *fakeKratos) taken() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	got := f.paths
	f.paths = nil
	return got
}

// newRefreshService는 kratos를 Kratos 관리 API로 쓰는 Service를 띄우고 리프레시 토큰 훅 주소를 반환한다.
func newRefreshService(t *testing.T, kratos string) string {
	t.Helper()
	service := httptest.NewServer(consent.New("", consent.Upstreams{KratosAdmin: kratos}).Handler())
	t.Cleanup(service.Close)
	return service.URL + layout.RefreshHookPath
}

// hookBody는 Hydra가 subject의 리프레시 토큰 갱신에 보내는 본문이다. session에는 승인 요청을 수락할 때의 클레임이 들어 있다.
func hookBody(subject string) string {
	return `{"subject":"` + subject + `","session":{"id_token":{"id_token_claims":{"sub":"` + subject + `",` +
		`"ext":{"name":"옛 이름","email_verified":false}},"headers":{"extra":{}},"username":"","subject":"` + subject + `"},` +
		`"extra":{"schema_id":"default","email":"me@example.com","email_verified":false,"name":"옛 이름"},` +
		`"client_id":"client-1","consent_challenge":"c1","exclude_not_before_claim":false,"allowed_top_level_claims":[]},` +
		`"requester":{"client_id":"client-1","granted_scopes":["openid","offline_access"],"granted_audience":["app-api"],` +
		`"grant_types":["refresh_token"]},"client_id":"client-1","granted_scopes":["openid","offline_access"],` +
		`"granted_audience":["app-api"]}`
}

// hydraHeader는 Hydra가 훅 요청에 붙이는 헤더다.
var hydraHeader = http.Header{"Content-Type": {"application/json; charset=UTF-8"}}

// sessionJSON은 claims를 액세스 토큰과 ID 토큰에 담는 훅 응답 본문이다.
func sessionJSON(claims string) string {
	return `{"session":{"access_token":` + claims + `,"id_token":` + claims + `}}`
}

func TestRefresh(t *testing.T) {
	cases := []struct {
		name, identity, claims string
	}{
		{
			"회원의 갱신은 Kratos에서 읽은 현재 클레임을 액세스 토큰과 ID 토큰에 담아 200으로 응답한다",
			identityJSON,
			`{"email":"me@example.com","email_verified":true,"name":"나","schema_id":"default"}`,
		},
		{
			"승인 뒤에 이름이 바뀌고 이메일 인증을 마친 회원의 갱신은 바뀐 이름과 email_verified true를 담는다",
			`{"id":"identity-1","schema_id":"default","state":"active","traits":{"email":"me@example.com","name":"새 이름"},` +
				`"verifiable_addresses":[{"value":"me@example.com","via":"email","verified":true}]}`,
			`{"email":"me@example.com","email_verified":true,"name":"새 이름","schema_id":"default"}`,
		},
		{
			"게스트의 갱신은 게스트 schema_id와 이름을 담고 email 없이 email_verified가 false다",
			`{"id":"identity-1","schema_id":"guest","state":"active","traits":{"handle":"g1@guest.invalid","name":"민수"},` +
				`"verifiable_addresses":[{"value":"g1@guest.invalid","via":"email","verified":true}]}`,
			`{"email_verified":false,"name":"민수","schema_id":"guest"}`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			kratos := &fakeKratos{identities: map[string]string{"identity-1": c.identity}}
			server := httptest.NewServer(kratos)
			t.Cleanup(server.Close)
			resp := request(t, "POST", newRefreshService(t, server.URL), hydraHeader, hookBody("identity-1"))
			require.Equal(t, 200, resp.status, "응답 %+v", resp)
			require.Equal(t, sessionJSON(c.claims), resp.body)
			got := kratos.taken()
			require.Len(t, got, 1, "Kratos가 받은 요청")
			require.Equal(t, "GET /admin/identities/identity-1", got[0])
		})
	}
	t.Run("subject는 경로의 한 단계로 이스케이프해 조회한다", func(t *testing.T) {
		kratos := &fakeKratos{}
		server := httptest.NewServer(kratos)
		t.Cleanup(server.Close)
		request(t, "POST", newRefreshService(t, server.URL), hydraHeader, hookBody("a/b?c"))
		got := kratos.taken()
		require.Len(t, got, 1, "Kratos가 받은 요청")
		require.Equal(t, "GET /admin/identities/a%2Fb%3Fc", got[0])
	})
}

func TestRefreshRejected(t *testing.T) {
	t.Run("Kratos에 subject의 identity가 없으면(404) 403으로 응답한다", func(t *testing.T) {
		server := httptest.NewServer(&fakeKratos{})
		t.Cleanup(server.Close)
		resp := request(t, "POST", newRefreshService(t, server.URL), hydraHeader, hookBody("identity-1"))
		require.Equal(t, 403, resp.status, "응답 %+v", resp)
		require.Contains(t, resp.body, `"id":"identity_not_found"`)
	})
}

func TestRefreshInactive(t *testing.T) {
	for name, state := range map[string]string{
		"state가 inactive이면": `"state":"inactive",`, "state가 빈 값이면": `"state":"",`, "state가 없으면": ``,
	} {
		t.Run("identity가 있어도 "+name+" 403으로 응답한다", func(t *testing.T) {
			body := strings.Replace(identityJSON, `"state":"active",`, state, 1)
			server := httptest.NewServer(&fakeKratos{identities: map[string]string{"identity-1": body}})
			t.Cleanup(server.Close)
			resp := request(t, "POST", newRefreshService(t, server.URL), hydraHeader, hookBody("identity-1"))
			require.Equal(t, 403, resp.status, "응답 %+v", resp)
			require.Contains(t, resp.body, `"id":"identity_inactive"`)
		})
	}
}

func TestRefreshUnavailable(t *testing.T) {
	for _, status := range []int{400, 401, 500, 503} {
		t.Run("Kratos가 "+http.StatusText(status)+"로 답하면 502로 응답한다", func(t *testing.T) {
			server := httptest.NewServer(&fakeKratos{status: status})
			t.Cleanup(server.Close)
			resp := request(t, "POST", newRefreshService(t, server.URL), hydraHeader, hookBody("identity-1"))
			require.Equal(t, 502, resp.status, "응답 %+v", resp)
			require.Equal(t, unavailableJSON, resp.body)
		})
	}
	t.Run("Kratos가 JSON이 아닌 본문으로 답하면 502로 응답한다", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "<html>")
		}))
		t.Cleanup(server.Close)
		resp := request(t, "POST", newRefreshService(t, server.URL), hydraHeader, hookBody("identity-1"))
		require.Equal(t, 502, resp.status, "응답 %+v", resp)
	})
	for name, body := range map[string]string{
		"traits가 문자열인 identity":  `{"id":"identity-1","schema_id":"default","state":"active","traits":"me@example.com"}`,
		"schema_id가 수인 identity": `{"id":"identity-1","schema_id":1,"state":"active","traits":{}}`,
	} {
		t.Run("Kratos가 "+name+"로 답하면 502로 응답한다", func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, body)
			}))
			t.Cleanup(server.Close)
			resp := request(t, "POST", newRefreshService(t, server.URL), hydraHeader, hookBody("identity-1"))
			require.Equal(t, 502, resp.status, "응답 %+v", resp)
			require.Equal(t, unavailableJSON, resp.body)
		})
	}
	t.Run("Kratos에 연결할 수 없으면 502로 응답한다", func(t *testing.T) {
		server := httptest.NewServer(&fakeKratos{})
		server.Close()
		resp := request(t, "POST", newRefreshService(t, server.URL), hydraHeader, hookBody("identity-1"))
		require.Equal(t, 502, resp.status, "응답 %+v", resp)
		require.Equal(t, unavailableJSON, resp.body)
	})
	t.Run("Kratos가 RefreshTimeout 안에 답하지 않으면 그 시간에 502로 응답한다", func(t *testing.T) {
		server := httptest.NewServer(&fakeKratos{delay: consent.RefreshTimeout + 2*time.Second,
			identities: map[string]string{"identity-1": identityJSON}})
		t.Cleanup(server.Close)
		start := time.Now()
		resp := request(t, "POST", newRefreshService(t, server.URL), hydraHeader, hookBody("identity-1"))
		elapsed := time.Since(start)
		require.Equal(t, 502, resp.status, "응답 %+v", resp)
		require.GreaterOrEqual(t, elapsed, consent.RefreshTimeout, "걸린 시간")
		require.LessOrEqual(t, elapsed, consent.RefreshTimeout+time.Second, "걸린 시간")
	})
}

func TestRefreshInvalidRequest(t *testing.T) {
	cases := []struct {
		name, method, contentType, body string
		status                          int
	}{
		{"GET 요청은 405로 응답한다", "GET", "application/json", "", 405},
		{"JSON이 아닌 본문은 400으로 응답한다", "POST", "application/json", "{", 400},
		{"subject가 없는 본문은 400으로 응답한다", "POST", "application/json", `{"session":{}}`, 400},
		{"subject가 빈 본문은 400으로 응답한다", "POST", "application/json", `{"subject":""}`, 400},
		{"Content-Type이 JSON이 아니면 400으로 응답한다", "POST", "text/plain", hookBody("identity-1"), 400},
		{"64 KiB를 넘는 본문은 400으로 응답한다", "POST", "application/json",
			`{"subject":"identity-1","pad":"` + strings.Repeat("a", 1<<16) + `"}`, 400},
	}
	for _, c := range cases {
		t.Run(c.name+"(Kratos를 호출하지 않는다)", func(t *testing.T) {
			kratos := &fakeKratos{identities: map[string]string{"identity-1": identityJSON}}
			server := httptest.NewServer(kratos)
			t.Cleanup(server.Close)
			resp := request(t, c.method, newRefreshService(t, server.URL), http.Header{"Content-Type": {c.contentType}}, c.body)
			require.Equal(t, c.status, resp.status, "응답 %+v", resp)
			require.Empty(t, kratos.taken())
		})
	}
}

func TestRefreshHookPath(t *testing.T) {
	t.Run("deploy/hydra/hydra.yml은 승인 서비스의 RefreshHookPath를 리프레시 토큰 훅으로 호출한다", func(t *testing.T) {
		hydraYML, err := os.ReadFile("../../deploy/hydra/hydra.yml")
		require.NoError(t, err)
		address := net.JoinHostPort(layout.ConsentHost, strconv.Itoa(layout.ConsentPort))
		want := "\n  refresh_token_hook: http://" + address + layout.RefreshHookPath + "\n"
		require.Contains(t, string(hydraYML), want)
	})
}
