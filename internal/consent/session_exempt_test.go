package consent_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/consent"
)

// exemptService는 2단계 인증을 요구하지 않는 identity가 exempt인 인가 서비스를 띄운다. session(whoami 본문)이 ory_kratos_session=me의
// 세션이고, consent_challenge c1은 subject가 identity-1인 인가 요청 body다. 인가 화면 주소는 https://app.example.com/consent다.
func exemptService(t *testing.T, body, session string, exempt ...string) (string, *fakeOry, *recordBuffer) {
	t.Helper()
	f := &fakeOry{requests: map[string]string{"c1": body}, sessions: map[string]string{"ory_kratos_session=me": session}}
	ory := httptest.NewServer(f)
	t.Cleanup(ory.Close)
	records := &recordBuffer{}
	s := consent.New("https://app.example.com/consent",
		consent.Upstreams{HydraAdmin: ory.URL, KratosAdmin: ory.URL, KratosPublic: ory.URL})
	s.SecondFactorExempt = exempt
	s.Records = records
	service := httptest.NewServer(s.Handler())
	t.Cleanup(service.Close)
	return service.URL, f, records
}

// exemptMetadataBody는 https client_id 클라이언트의 인가 요청 본문이다. 이전 승인이 있어 Hydra가 skip으로 답한 요청이다.
func exemptMetadataBody() string {
	return metadataRequest{scope: []string{"mcp:read"}, query: redirectTo("https://app.example.com/cb"), skip: true}.json()
}

// exemptResponses는 cookie의 브라우저로 인가 요청 c1을 처음 받고, 값을 읽고, 수락한 응답이다.
func exemptResponses(t *testing.T, address, cookie string) (start, read, decided result) {
	t.Helper()
	header := http.Header{}
	if cookie != "" {
		header.Set("Cookie", cookie)
	}
	start = request(t, "GET", address+"/consent?consent_challenge=c1", header, "")
	read = request(t, "GET", address+"/consent/request?consent_challenge=c1", header, "")
	decided = request(t, "POST", address+"/consent", jsonHeader("Cookie", cookie), `{"consent_challenge":"c1","accept":true}`)
	return start, read, decided
}

func TestSecondFactorExempt(t *testing.T) {
	password := sessionWith("identity-1", "aal1", "password", time.Second)
	t.Run("목록에 있는 회원은 2단계 인증 없는 세션으로 인가 화면에 가서 값을 읽고 수락하며 계정 접근 기록이 남는다", func(t *testing.T) {
		address, f, records := exemptService(t, exemptMetadataBody(), password, "identity-2", "identity-1")
		start, read, decided := exemptResponses(t, address, "ory_kratos_session=me")
		require.Equal(t, 303, start.status, "응답 %+v", start)
		require.Equal(t, "https://app.example.com/consent?consent_challenge=c1", start.location)
		require.Equal(t, 200, read.status, "응답 %+v", read)
		require.Contains(t, read.body, `"client_id":"`+metadataClientID+`"`)
		require.Equal(t, 200, decided.status, "응답 %+v", decided)
		puts := f.taken()
		require.Len(t, puts, 1)
		require.Equal(t, "accept", puts[0].action)
		require.Equal(t, []any{"mcp:read"}, puts[0].body["grant_scope"])
		require.Len(t, records.lines(), 1)
		require.Contains(t, records.lines()[0], `"event":"client_approved","identity_id":"identity-1"`)
	})
	t.Run("목록에 없는 회원은 2단계 인증 없는 세션으로 값을 읽거나 수락하면 403 second_factor_required를 받는다", func(t *testing.T) {
		address, f, records := exemptService(t, exemptMetadataBody(), password, "identity-2")
		start, read, decided := exemptResponses(t, address, "ory_kratos_session=me")
		require.Equal(t, "https://app.example.com/consent?consent_challenge=c1", start.location, "응답 %+v", start)
		for _, resp := range []result{read, decided} {
			require.Equal(t, 403, resp.status, "응답 %+v", resp)
			require.Equal(t, secondFactorRequiredJSON, resp.body)
		}
		require.Empty(t, f.taken())
		require.Empty(t, records.lines())
	})
	for name, session := range guestSessions {
		t.Run(name+"은 identity가 목록에 있어도 인가 요청이 access_denied로 거부된다", func(t *testing.T) {
			address, f, records := exemptService(t, exemptMetadataBody(), session, "identity-1")
			start, read, decided := exemptResponses(t, address, "ory_kratos_session=me")
			require.Equal(t, []int{303, 410, 200}, []int{start.status, read.status, decided.status})
			puts := f.taken()
			require.Len(t, puts, 3)
			for i := range puts {
				assertRejected(t, puts[i:i+1])
			}
			require.Empty(t, records.lines())
		})
	}
}

func TestSecondFactorExemptOtherSession(t *testing.T) {
	other := sessionWith("identity-2", "aal1", "password", time.Second)
	for _, c := range []struct{ name, session, cookie, exempt string }{
		{"인가 요청의 사용자만 목록에 있고 세션은 다른 회원의 것이면", other, "ory_kratos_session=me", "identity-1"},
		{"세션의 회원만 목록에 있고 인가 요청의 사용자와 다르면", other, "ory_kratos_session=me", "identity-2"},
		{"인가 요청의 사용자가 목록에 있어도 세션 쿠키가 없으면", other, "", "identity-1"},
		{"인가 요청의 사용자가 목록에 있어도 Kratos에 없는 세션이면", other, "ory_kratos_session=expired", "identity-1"},
		{"인가 요청의 사용자가 목록에 있어도 Kratos가 2단계 인증을 요구하는 세션이면", aal2Required, "ory_kratos_session=me", "identity-1"},
	} {
		t.Run(c.name+" 처음 받은 인가 요청은 access_denied로 거부하고 읽기와 수락에는 403 consent_forbidden으로 답한다", func(t *testing.T) {
			address, f, records := exemptService(t, exemptMetadataBody(), c.session, c.exempt)
			start, read, decided := exemptResponses(t, address, c.cookie)
			require.Equal(t, 303, start.status, "응답 %+v", start)
			for _, resp := range []result{read, decided} {
				require.Equal(t, 403, resp.status, "응답 %+v", resp)
				require.Equal(t, forbiddenJSON, resp.body)
			}
			assertRejected(t, f.taken())
			require.Empty(t, records.lines())
		})
	}
}

func TestSecondFactorExemptOtherClient(t *testing.T) {
	for name, exempt := range map[string][]string{"목록에 있는": {"identity-1"}, "목록에 없는": {"identity-2"}} {
		t.Run("https client_id 클라이언트가 아니면 "+name+" 회원은 2단계 인증 없는 세션으로 읽고 수락한다", func(t *testing.T) {
			address, f, _ := exemptService(t, consentRequestJSON(false, false),
				sessionWith("identity-1", "aal1", "password", time.Second), exempt...)
			start, read, decided := exemptResponses(t, address, "ory_kratos_session=me")
			require.Equal(t, "https://app.example.com/consent?consent_challenge=c1", start.location, "응답 %+v", start)
			require.Equal(t, 200, read.status, "응답 %+v", read)
			require.Equal(t, 200, decided.status, "응답 %+v", decided)
			assertAccepted(t, f.taken())
		})
	}
}
