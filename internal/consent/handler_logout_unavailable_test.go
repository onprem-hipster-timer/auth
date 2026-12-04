package consent_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// assertUnavailable은 resp가 이동 없는 502인지 검사한다.
func assertUnavailable(t *testing.T, resp result) {
	t.Helper()
	require.Equal(t, 502, resp.status, "응답 %+v", resp)
	require.Empty(t, resp.location)
	require.Equal(t, unavailableJSON, resp.body)
}

func TestLogoutUnavailable(t *testing.T) {
	t.Run("Hydra가 로그아웃 요청 조회에 500으로 답하면 수락·거부하지 않고 이동 없이 502로 응답한다", func(t *testing.T) {
		f := &fakeLogouts{requests: map[string]string{"l1": logoutRequestJSON(true)}, status: 500}
		assertUnavailable(t, logout(t, f, "?logout_challenge=l1"))
		require.Empty(t, f.taken())
	})
	for rp, name := range map[bool]string{true: "수락", false: "거부"} {
		t.Run("Hydra가 "+name+"에 500으로 답하면 이동 없이 502로 응답한다", func(t *testing.T) {
			f := &fakeLogouts{requests: map[string]string{"l1": logoutRequestJSON(rp)}, put: 500}
			assertUnavailable(t, logout(t, f, "?logout_challenge=l1"))
		})
	}
	for name, body := range map[string]string{"redirect_to가 없는 본문": `{}`, "redirect_to가 빈 값인 본문": `{"redirect_to":""}`, "JSON이 아닌 본문": `ok`} {
		t.Run("Hydra가 수락에 "+name+"으로 답하면 이동 없이 502로 응답한다", func(t *testing.T) {
			f := &fakeLogouts{requests: map[string]string{"l1": logoutRequestJSON(true)}, accepted: body}
			assertUnavailable(t, logout(t, f, "?logout_challenge=l1"))
		})
	}
	t.Run("Hydra가 로그아웃 요청으로 읽을 수 없는 본문으로 답하면 수락·거부하지 않고 이동 없이 502로 응답한다", func(t *testing.T) {
		f := &fakeLogouts{requests: map[string]string{"l1": `{"challenge":"l1","rp_initiated":"true"}`}}
		assertUnavailable(t, logout(t, f, "?logout_challenge=l1"))
		require.Empty(t, f.taken())
	})
	t.Run("Hydra에 닿지 않으면 이동 없이 502로 응답한다", func(t *testing.T) {
		assertUnavailable(t, request(t, "GET", unreachableService(t)+"/consent/logout?logout_challenge=l1", nil, ""))
	})
	for _, status := range []int{404, 410} {
		t.Run("Hydra가 수락에 "+http.StatusText(status)+"로 답하면 이동 없이 그 상태의 invalid_logout_challenge로 응답한다", func(t *testing.T) {
			f := &fakeLogouts{requests: map[string]string{"l1": logoutRequestJSON(true)}, put: status}
			resp := logout(t, f, "?logout_challenge=l1")
			require.Equal(t, status, resp.status, "응답 %+v", resp)
			require.Empty(t, resp.location)
			require.Contains(t, resp.body, `"id":"invalid_logout_challenge"`)
		})
	}
}
