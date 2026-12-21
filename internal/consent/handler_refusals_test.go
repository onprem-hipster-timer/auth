package consent_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/ready"
)

// refusal은 apierror 목록의 오류 entry를 받는 요청 하나와 그 응답이다.
type refusal struct {
	entry, name string
	send        func(t *testing.T) result
	status      int
	body        string
}

// refusals는 인가 서비스가 답하는 오류마다 그 오류를 받는 요청이다.
var refusals = []refusal{
	{"InvalidRequestBody", "JSON이 아닌 인가 결정", func(t *testing.T) result {
		return request(t, "POST", newTestService(t, &fakeOry{}, "")+"/consent", jsonHeader(), `consent_challenge=c1`)
	}, 400, invalidBodyJSON},
	{"Unavailable", "Hydra가 500으로 답할 때의 인가 요청", func(t *testing.T) result {
		return request(t, "GET", newTestService(t, &fakeOry{status: 500}, "")+"/consent?consent_challenge=c1", nil, "")
	}, 502, unavailableJSON},
	{"ConsentForbidden", "세션 없는 인가 결정", func(t *testing.T) result {
		f := &fakeOry{requests: map[string]string{"c1": consentRequestJSON(false, false)}}
		return request(t, "POST", newTestService(t, f, "")+"/consent", jsonHeader(), `{"consent_challenge":"c1","accept":true}`)
	}, 403, forbiddenJSON},
	{"SecondFactorRequired", "2단계 인증 없는 세션의 https client_id 클라이언트 인가 수락", func(t *testing.T) result {
		resp, _ := metadataDecide(t, sessionWith("identity-1", "aal1", "password", time.Second))
		return resp
	}, 403, secondFactorRequiredJSON},
	{"InvalidConsentChallenge", "consent_challenge가 없는 인가 요청", func(t *testing.T) result {
		return request(t, "GET", newTestService(t, &fakeOry{}, "")+"/consent", nil, "")
	}, 400, `{"error":{"id":"invalid_consent_challenge","code":400,"status":"Bad Request","reason":"인가 요청을 찾을 수 없습니다."}}`},
	{"InvalidLogoutChallenge", "logout_challenge가 없는 로그아웃 요청", func(t *testing.T) result {
		return logout(t, &fakeLogouts{}, "")
	}, 400, `{"error":{"id":"invalid_logout_challenge","code":400,"status":"Bad Request","reason":"로그아웃 요청을 찾을 수 없습니다."}}`},
	{"IDTokenHintRequired", "id_token_hint 없이 시작한 로그아웃 요청", func(t *testing.T) result {
		return logout(t, &fakeLogouts{requests: map[string]string{"l1": logoutRequestJSON(false)}}, "?logout_challenge=l1")
	}, 400, idTokenHintRequiredJSON},
	{"IdentityNotFound", "identity가 없는 subject의 리프레시 토큰 갱신", func(t *testing.T) result {
		server := httptest.NewServer(&fakeKratos{})
		t.Cleanup(server.Close)
		return request(t, "POST", newRefreshService(t, server.URL), hydraHeader, hookBody("identity-1"))
	}, 403, `{"error":{"id":"identity_not_found","code":403,"status":"Forbidden","reason":"토큰의 subject인 identity가 없습니다."}}`},
	{"IdentityInactive", "비활성 identity의 리프레시 토큰 갱신", func(t *testing.T) result {
		inactive := strings.Replace(identityJSON, `"state":"active"`, `"state":"inactive"`, 1)
		server := httptest.NewServer(&fakeKratos{identities: map[string]string{"identity-1": inactive}})
		t.Cleanup(server.Close)
		return request(t, "POST", newRefreshService(t, server.URL), hydraHeader, hookBody("identity-1"))
	}, 403, `{"error":{"id":"identity_inactive","code":403,"status":"Forbidden","reason":"토큰의 subject인 identity가 비활성 상태입니다."}}`},
	{"NotReady", "Kratos가 준비되지 않았을 때의 상태 확인", func(t *testing.T) result {
		return kratosReady(t, func(context.Context) error { return ready.ErrNotReady })
	}, 503, `{"errors":{"kratos":"준비되지 않았습니다."}}`},
}

func TestRefusals(t *testing.T) {
	for _, r := range refusals {
		t.Run(r.name+"은 "+r.entry+"의 상태와 본문으로 답한다", func(t *testing.T) {
			resp := r.send(t)
			require.Equal(t, r.status, resp.status, "응답 %+v", resp)
			require.Equal(t, r.body, resp.body)
		})
	}
	t.Run("인가 서비스가 답하는 apierror 목록의 오류마다 그 오류를 받는 요청이 있다", func(t *testing.T) {
		var entries []string
		for _, r := range refusals {
			entries = append(entries, r.entry)
		}
		require.ElementsMatch(t, apierror.Consent, entries)
	})
}
