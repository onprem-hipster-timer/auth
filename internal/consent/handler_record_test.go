package consent_test

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/consent"
)

// recordBuffer는 인가 서비스가 계정 접근 기록을 쓰는 출력이다.
type recordBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *recordBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

var recordedAt = regexp.MustCompile(`"at":"[^"]*"`)

// lines는 지금까지 쓴 줄이다. 각 줄의 at 값은 AT로 바꾼다.
func (b *recordBuffer) lines() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []string
	for line := range strings.Lines(b.buf.String()) {
		out = append(out, recordedAt.ReplaceAllString(strings.TrimSuffix(line, "\n"), `"at":"AT"`))
	}
	return out
}

// newRecordedService는 f를 Hydra, Kratos로 쓰고 settings인 인가 서비스를 records에 계정 접근 기록을 쓰도록 띄우고 그 주소를 반환한다.
func newRecordedService(t *testing.T, f http.Handler, uiURL string, settings clientconfig.Settings, records io.Writer,
) string {
	t.Helper()
	ory := httptest.NewServer(f)
	t.Cleanup(ory.Close)
	s := consent.New(uiURL, consent.Upstreams{HydraAdmin: ory.URL, KratosAdmin: ory.URL, KratosPublic: ory.URL})
	s.ClientIDs = settings
	s.Records = records
	service := httptest.NewServer(s.Handler())
	t.Cleanup(service.Close)
	return service.URL
}

// withAddress는 h에 Envoy가 정한 클라이언트 주소 헤더를 더한 헤더다.
func withAddress(h http.Header, address string) http.Header {
	h.Set("X-Envoy-External-Address", address)
	return h
}

const approvedClient1 = `{"audit":"account_access","event":"client_approved","identity_id":"identity-1","ip":"203.0.113.7",` +
	`"at":"AT","client_id":"client-1","scope":["openid","offline_access"]}`

func TestRecordApproved(t *testing.T) {
	session := map[string]string{"ory_kratos_session=me": "identity-1"}
	t.Run("화면에서 수락하면 계정, 클라이언트 주소, 클라이언트, 준 scope를 한 줄 쓴다", func(t *testing.T) {
		records := &recordBuffer{}
		f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(false, false)}, sessions: session}
		resp := request(t, "POST", newRecordedService(t, f, "", clientconfig.Default(), records)+"/consent",
			withAddress(jsonHeader("Cookie", "ory_kratos_session=me"), "203.0.113.7"), `{"consent_challenge":"c1","accept":true}`)
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Equal(t, []string{approvedClient1}, records.lines())
	})
	for name, c := range map[string]struct{ skip, skipConsent bool }{
		"Hydra가 skip으로 답해":            {true, false},
		"클라이언트의 skip_consent가 true여서": {false, true},
	} {
		t.Run(name+" 화면 없이 수락해도 한 줄 쓴다", func(t *testing.T) {
			records := &recordBuffer{}
			f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(c.skip, c.skipConsent)}}
			resp := request(t, "GET", newRecordedService(t, f, "", clientconfig.Default(), records)+"/consent?consent_challenge=c1",
				withAddress(http.Header{}, "203.0.113.7"), "")
			require.Equal(t, 303, resp.status, "응답 %+v", resp)
			require.Equal(t, []string{approvedClient1}, records.lines())
		})
	}
	t.Run("클라이언트 주소 헤더가 없으면 ip를 null로 쓴다", func(t *testing.T) {
		records := &recordBuffer{}
		f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(true, false)}}
		request(t, "GET", newRecordedService(t, f, "", clientconfig.Default(), records)+"/consent?consent_challenge=c1", nil, "")
		require.Equal(t, []string{strings.Replace(approvedClient1, `"ip":"203.0.113.7"`, `"ip":null`, 1)}, records.lines())
	})
	all := []string{"mcp:read", "mcp:write", "offline_access"}
	for name, c := range map[string]struct{ body, scope string }{
		"쓰기를 끄고": {`{"consent_challenge":"c1","accept":true}`, `["mcp:read","offline_access"]`},
		"쓰기를 켜고": {`{"consent_challenge":"c1","accept":true,"write":true}`, `["mcp:read","mcp:write","offline_access"]`},
	} {
		t.Run("https client_id 클라이언트를 "+name+" 수락하면 실제로 준 scope를 쓴다", func(t *testing.T) {
			records := &recordBuffer{}
			m := metadataRequest{scope: all, query: redirectTo("https://app.example.com/cb")}
			f := &fakeOry{requests: map[string]string{"c1": m.json()}, sessions: map[string]string{"ory_kratos_session=me": secondFactorSession("identity-1", "totp")}}
			resp := request(t, "POST", newRecordedService(t, f, "", clientconfig.Default(), records)+"/consent",
				withAddress(jsonHeader("Cookie", "ory_kratos_session=me"), "203.0.113.7"), c.body)
			require.Equal(t, 200, resp.status, "응답 %+v", resp)
			require.Equal(t, []string{`{"audit":"account_access","event":"client_approved","identity_id":"identity-1",` +
				`"ip":"203.0.113.7","at":"AT","client_id":"` + metadataClientID + `","scope":` + c.scope + `}`}, records.lines())
		})
	}
}

func TestRecordApprovedNotWritten(t *testing.T) {
	session := map[string]string{"ory_kratos_session=me": "identity-1"}
	t.Run("화면에서 거부하면 쓰지 않는다", func(t *testing.T) {
		records := &recordBuffer{}
		f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(false, false)}, sessions: session}
		resp := request(t, "POST", newRecordedService(t, f, "", clientconfig.Default(), records)+"/consent",
			jsonHeader("Cookie", "ory_kratos_session=me"), `{"consent_challenge":"c1","accept":false}`)
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Empty(t, records.lines())
	})
	t.Run("계정이 비활성이라 수락 대신 거부하면 쓰지 않는다", func(t *testing.T) {
		records := &recordBuffer{}
		f := &fakeOry{
			requests: map[string]string{"c1": consentRequestJSON(false, false)}, sessions: session,
			identity: strings.Replace(identityJSON, `"active"`, `"inactive"`, 1),
		}
		resp := request(t, "POST", newRecordedService(t, f, "", clientconfig.Default(), records)+"/consent",
			jsonHeader("Cookie", "ory_kratos_session=me"), `{"consent_challenge":"c1","accept":true}`)
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Equal(t, "reject", f.taken()[0].action)
		require.Empty(t, records.lines())
	})
	t.Run("인가 화면으로 보내면 쓰지 않는다", func(t *testing.T) {
		records := &recordBuffer{}
		f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(false, false)}}
		resp := request(t, "GET", newRecordedService(t, f, "https://app.example.com/consent", clientconfig.Default(), records)+
			"/consent?consent_challenge=c1", nil, "")
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		require.Empty(t, records.lines())
	})
	t.Run("인가 화면 값을 읽거나 토큰을 갱신하면 쓰지 않는다", func(t *testing.T) {
		records := &recordBuffer{}
		f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(false, false)}, sessions: session}
		address := newRecordedService(t, f, "", clientconfig.Default(), records)
		describe := request(t, "GET", address+"/consent/request?consent_challenge=c1", http.Header{"Cookie": {"ory_kratos_session=me"}}, "")
		require.Equal(t, 200, describe.status, "응답 %+v", describe)
		refresh := request(t, "POST", address+"/hooks/refresh-token", jsonHeader(), `{"subject":"identity-1"}`)
		require.Equal(t, 200, refresh.status, "응답 %+v", refresh)
		require.Empty(t, records.lines())
	})
}

// failingRecords는 쓰기마다 실패하는 출력이다.
type failingRecords struct{}

func (failingRecords) Write([]byte) (int, error) { return 0, errors.New("쓸 수 없음") }

func TestRecordWriteFailure(t *testing.T) {
	t.Run("기록을 쓰지 못해도 수락하고 200 redirect_to로 응답한다", func(t *testing.T) {
		f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(false, false)}, sessions: map[string]string{"ory_kratos_session=me": "identity-1"}}
		resp := request(t, "POST", newRecordedService(t, f, "", clientconfig.Default(), failingRecords{})+"/consent",
			jsonHeader("Cookie", "ory_kratos_session=me"), `{"consent_challenge":"c1","accept":true}`)
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		require.Equal(t, `{"redirect_to":"https://auth.example.com/oauth2/auth?accept=1"}`, resp.body)
	})
	t.Run("기록을 쓰지 못해도 철회하고 204로 응답한다", func(t *testing.T) {
		f := &fakeApprovals{fakeOry: &fakeOry{sessions: map[string]string{"ory_kratos_session=me": "identity-1"}}}
		resp := request(t, "DELETE", newRecordedService(t, f, "", clientconfig.Default(), failingRecords{})+"/consent/approvals",
			jsonHeader("Cookie", "ory_kratos_session=me"), `{"client_id":"client-1"}`)
		require.Equal(t, 204, resp.status, "응답 %+v", resp)
	})
}

func TestRecordRevoked(t *testing.T) {
	newFake := func() *fakeApprovals {
		return &fakeApprovals{fakeOry: &fakeOry{sessions: map[string]string{"ory_kratos_session=me": "identity-1"}}}
	}
	t.Run("승인을 철회하면 계정, 클라이언트 주소, 클라이언트를 한 줄 쓴다", func(t *testing.T) {
		records := &recordBuffer{}
		resp := request(t, "DELETE", newRecordedService(t, newFake(), "", clientconfig.Default(), records)+"/consent/approvals",
			withAddress(jsonHeader("Cookie", "ory_kratos_session=me"), "2001:db8::7"), `{"client_id":"client-1"}`)
		require.Equal(t, 204, resp.status, "응답 %+v", resp)
		require.Equal(t, []string{`{"audit":"account_access","event":"client_revoked","identity_id":"identity-1",` +
			`"ip":"2001:db8::7","at":"AT","client_id":"client-1"}`}, records.lines())
	})
	t.Run("Hydra가 철회에 실패하면 쓰지 않는다", func(t *testing.T) {
		records := &recordBuffer{}
		f := &revokeFailing{newFake()}
		resp := request(t, "DELETE", newRecordedService(t, f, "", clientconfig.Default(), records)+"/consent/approvals",
			jsonHeader("Cookie", "ory_kratos_session=me"), `{"client_id":"client-1"}`)
		require.Equal(t, 502, resp.status, "응답 %+v", resp)
		require.Empty(t, records.lines())
	})
	t.Run("세션이 없거나 본문이 잘못된 철회와 목록 조회는 쓰지 않는다", func(t *testing.T) {
		records := &recordBuffer{}
		f := newFake()
		f.pages = [][]string{{approvalJSON(consentRequestJSON(false, false), []string{"openid"}, "2026-12-01T00:00:00Z")}}
		address := newRecordedService(t, f, "", clientconfig.Default(), records) + "/consent/approvals"
		require.Equal(t, 403, request(t, "DELETE", address, jsonHeader(), `{"client_id":"client-1"}`).status)
		require.Equal(t, 400, request(t, "DELETE", address, jsonHeader("Cookie", "ory_kratos_session=me"), `{}`).status)
		require.Equal(t, 200, request(t, "GET", address, http.Header{"Cookie": {"ory_kratos_session=me"}}, "").status)
		require.Empty(t, records.lines())
	})
}

// revokeFailing은 철회 요청에 500으로 답하는 fakeApprovals다.
type revokeFailing struct{ *fakeApprovals }

func (f *revokeFailing) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodDelete && r.URL.Path == "/admin/oauth2/auth/sessions/consent" {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	f.fakeApprovals.ServeHTTP(w, r)
}
