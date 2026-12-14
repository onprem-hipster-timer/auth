package consent_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// guestSessions는 subject인 게스트(회원 schema가 아닌 identity)의 세션이다.
var guestSessions = map[string]string{
	"게스트의 AAL1 세션":               schemaSessionWith("guest", "identity-1", "aal1", "password", time.Second),
	"schema id가 없는 identity의 세션": `{"identity":{"id":"identity-1"},"authenticator_assurance_level":"aal1","authentication_methods":[]}`,
	"TOTP를 마친 게스트의 AAL2 세션":      schemaSessionWith("guest", "identity-1", "aal2", "password", time.Minute, "totp", time.Second),
}

func TestGuestMetadataClient(t *testing.T) {
	for name, session := range guestSessions {
		for _, c := range []struct {
			action string
			call   func(*testing.T, string) (result, []put)
			status int
		}{
			{"브라우저로 온 인가 요청은 인가 화면 없이", metadataStart, 303},
			{"세션으로 인가를 수락하면 200 redirect_to로 답하고", metadataDecide, 200},
			{"세션으로 인가를 거부하면 200 redirect_to로 답하고", metadataDeny, 200},
			{"세션으로 인가 요청 값을 읽으면 410 invalid_consent_challenge로 답하고", metadataDescribe, 410},
		} {
			t.Run(name+"의 https client_id 클라이언트 "+c.action+" access_denied로 거부한다", func(t *testing.T) {
				resp, puts := c.call(t, session)
				require.Equal(t, c.status, resp.status, "응답 %+v", resp)
				require.NotContains(t, resp.location+resp.body, "consent_challenge=")
				require.NotContains(t, resp.body, "second_factor_required")
				assertRejected(t, puts)
			})
		}
	}
	t.Run("다른 identity의 게스트 세션으로 수락하면 403 consent_forbidden으로 답하고 수락·거부하지 않는다", func(t *testing.T) {
		resp, puts := metadataDecide(t, schemaSessionWith("guest", "identity-2", "aal1", "password", time.Second))
		require.Equal(t, 403, resp.status, "응답 %+v", resp)
		require.Equal(t, forbiddenJSON, resp.body)
		require.Empty(t, puts)
	})
}

// rejectFailing은 인가 요청 거부에 500으로 답하는 fakeOry다.
type rejectFailing struct{ *fakeOry }

func (f rejectFailing) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/reject") {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	f.fakeOry.ServeHTTP(w, r)
}

func TestGuestRejectUnavailable(t *testing.T) {
	t.Run("게스트 세션으로 인가 요청 값을 읽을 때 Hydra가 거부에 500으로 답하면 502로 답한다", func(t *testing.T) {
		m := metadataRequest{scope: []string{"mcp:read"}, query: redirectTo("https://app.example.com/cb")}
		f := &fakeOry{requests: map[string]string{"c1": m.json()},
			sessions: map[string]string{"ory_kratos_session=me": schemaSessionWith("guest", "identity-1", "aal1", "password", time.Second)}}
		resp := request(t, "GET", newTestService(t, rejectFailing{f}, "")+"/consent/request?consent_challenge=c1",
			http.Header{"Cookie": {"ory_kratos_session=me"}}, "")
		require.Equal(t, 502, resp.status, "응답 %+v", resp)
		require.Equal(t, unavailableJSON, resp.body)
	})
}

func TestGuestOtherClient(t *testing.T) {
	t.Run("https client_id 클라이언트가 아니면 게스트 세션으로 수락해도 수락한다", func(t *testing.T) {
		f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(false, false)},
			sessions: map[string]string{"ory_kratos_session=me": schemaSessionWith("guest", "identity-1", "aal1", "password", time.Second)}}
		resp := requestPost(t, newTestService(t, f, ""), `{"consent_challenge":"c1","accept":true}`)
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		assertAccepted(t, f.taken())
	})
}
