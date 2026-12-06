package consent_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
)

func TestRecordSecondFactorRequired(t *testing.T) {
	t.Run("2단계 인증 없는 세션으로 https client_id 클라이언트의 인가를 수락해 second_factor_required를 받으면 쓰지 않는다", func(t *testing.T) {
		records := &recordBuffer{}
		m := metadataRequest{scope: []string{"mcp:read"}, query: redirectTo("https://app.example.com/cb")}
		f := &fakeOry{requests: map[string]string{"c1": m.json()},
			sessions: map[string]string{"ory_kratos_session=me": sessionWith("identity-1", "aal1", "password", time.Second)}}
		address := newRecordedService(t, f, "https://app.example.com/consent", clientconfig.Default(), records)
		start := request(t, "GET", address+"/consent?consent_challenge=c1", http.Header{"Cookie": {"ory_kratos_session=me"}}, "")
		require.Equal(t, 303, start.status, "응답 %+v", start)
		resp := request(t, "POST", address+"/consent", jsonHeader("Cookie", "ory_kratos_session=me"), `{"consent_challenge":"c1","accept":true}`)
		require.Equal(t, 403, resp.status, "응답 %+v", resp)
		require.Empty(t, f.taken())
		require.Empty(t, records.lines())
	})
	t.Run("게스트 세션으로 https client_id 클라이언트의 인가를 수락해 access_denied로 거부되면 쓰지 않는다", func(t *testing.T) {
		records := &recordBuffer{}
		m := metadataRequest{scope: []string{"mcp:read"}, query: redirectTo("https://app.example.com/cb")}
		f := &fakeOry{requests: map[string]string{"c1": m.json()},
			sessions: map[string]string{"ory_kratos_session=me": schemaSessionWith("guest", "identity-1", "aal1", "password", time.Second)}}
		address := newRecordedService(t, f, "https://app.example.com/consent", clientconfig.Default(), records)
		resp := request(t, "POST", address+"/consent", jsonHeader("Cookie", "ory_kratos_session=me"), `{"consent_challenge":"c1","accept":true}`)
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
		assertRejected(t, f.taken())
		require.Empty(t, records.lines())
	})
}
