package consent_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/consent"
)

func TestStart(t *testing.T) {
	for _, c := range []struct {
		name              string
		skip, skipConsent bool
	}{{"skip_consent 클라이언트", false, true}, {"Hydra가 skip으로 답한", true, false}} {
		t.Run(c.name+"의 인가 요청은 요청한 scope, audience와 identity 클레임으로 수락하고 redirect_to로 303 응답한다", func(t *testing.T) {
			f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(c.skip, c.skipConsent)}}
			resp := request(t, "GET", newTestService(t, f, "")+"/consent?consent_challenge=c1", nil, "")
			require.Equal(t, 303, resp.status, "응답 %+v", resp)
			require.Equal(t, "https://auth.example.com/oauth2/auth?accept=1", resp.location)
			assertAccepted(t, f.taken())
		})
	}
	t.Run("인가 화면이 필요한 인가 요청은 CONSENT_UI_URL이 있으면 consent_challenge를 붙인 그 주소로 303 응답하고 수락·거부하지 않는다", func(t *testing.T) {
		f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(false, false)}}
		resp := request(t, "GET", newTestService(t, f, "https://app.example.com/consent?lang=ko")+"/consent?consent_challenge=c1", nil, "")
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		require.Equal(t, "https://app.example.com/consent?consent_challenge=c1&lang=ko", resp.location)
		require.Empty(t, f.taken())
	})
	t.Run("인가 화면이 필요한 인가 요청은 CONSENT_UI_URL이 없으면 access_denied로 거부하고 redirect_to로 303 응답한다", func(t *testing.T) {
		f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(false, false)}}
		resp := request(t, "GET", newTestService(t, f, "")+"/consent?consent_challenge=c1", nil, "")
		puts := f.taken()
		require.Equal(t, 303, resp.status, "응답 %+v", resp)
		require.Equal(t, "https://auth.example.com/oauth2/auth?reject=1", resp.location)
		require.Len(t, puts, 1, "수락·거부")
		require.Equal(t, "reject", puts[0].action)
		require.Equal(t, "access_denied", puts[0].body["error"])
	})
}

func TestStartErrors(t *testing.T) {
	t.Run("consent_challenge가 없으면 Hydra를 호출하지 않고 400 invalid_consent_challenge로 응답한다", func(t *testing.T) {
		resp := request(t, "GET", newTestService(t, &fakeOry{}, "")+"/consent", nil, "")
		require.Equal(t, 400, resp.status, "응답 %+v", resp)
		require.Contains(t, resp.body, `"id":"invalid_consent_challenge","code":400`)
	})
	for _, status := range []int{404, 410} {
		t.Run("Hydra가 인가 요청 조회에 "+http.StatusText(status)+"로 답하면 그 상태의 invalid_consent_challenge로 응답한다", func(t *testing.T) {
			resp := request(t, "GET", newTestService(t, &fakeOry{status: status}, "")+"/consent?consent_challenge=c1", nil, "")
			require.Equal(t, status, resp.status, "응답 %+v", resp)
			require.Contains(t, resp.body, `"id":"invalid_consent_challenge"`)
		})
	}
	t.Run("Hydra가 500으로 답하면 502로 응답한다", func(t *testing.T) {
		resp := request(t, "GET", newTestService(t, &fakeOry{status: 500}, "")+"/consent?consent_challenge=c1", nil, "")
		require.Equal(t, 502, resp.status, "응답 %+v", resp)
		require.Equal(t, unavailableJSON, resp.body)
	})
	t.Run("Hydra가 인가 요청으로 읽을 수 없는 본문으로 답하면 수락·거부하지 않고 502로 응답한다", func(t *testing.T) {
		ory := &fakeOry{requests: map[string]string{"c1": `{"challenge":"c1","subject":["identity-1"]}`}}
		resp := request(t, "GET", newTestService(t, ory, "")+"/consent?consent_challenge=c1", nil, "")
		require.Equal(t, 502, resp.status, "응답 %+v", resp)
		require.Equal(t, unavailableJSON, resp.body)
		require.Empty(t, ory.taken())
	})
	t.Run("Hydra에 닿지 않으면 502로 응답한다", func(t *testing.T) {
		closed := httptest.NewServer(http.NotFoundHandler())
		closed.Close()
		service := httptest.NewServer(consent.New("", consent.Upstreams{HydraAdmin: closed.URL, KratosAdmin: closed.URL, KratosPublic: closed.URL}).Handler())
		t.Cleanup(service.Close)
		resp := request(t, "GET", service.URL+"/consent?consent_challenge=c1", nil, "")
		require.Equal(t, 502, resp.status, "응답 %+v", resp)
		require.Equal(t, unavailableJSON, resp.body)
	})
}
