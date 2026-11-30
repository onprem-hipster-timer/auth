//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const kratosAdmin = "http://127.0.0.1:4434"

// newGuestIdentity는 Kratos 관리 API로 handle을 인증한 주소로 둔 guest schema identity를 만들고 그 id를 돌려준다.
func newGuestIdentity(t *testing.T, handle, name string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"schema_id":            "guest",
		"traits":               map[string]any{"handle": handle, "name": name},
		"state":                "active",
		"credentials":          map[string]any{"password": map[string]any{"config": map[string]any{"password": password}}},
		"verifiable_addresses": []any{map[string]any{"value": handle, "via": "email", "verified": true, "status": "completed"}},
	})
	req, err := http.NewRequestWithContext(t.Context(), "POST", kratosAdmin+"/admin/identities", strings.NewReader(string(body)))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	var identity struct{ ID string }
	err = json.NewDecoder(resp.Body).Decode(&identity)
	require.NoError(t, err, "게스트 identity를 만들지 못함: %d", resp.StatusCode)
	require.Equal(t, 201, resp.StatusCode, "게스트 identity를 만들지 못함")
	require.NotEmpty(t, identity.ID, "게스트 identity를 만들지 못함")
	return identity.ID
}

// addressStatus는 Kratos 관리 API로 읽은 identity의 첫 인증 주소의 status다.
func addressStatus(t *testing.T, identityID string) string {
	t.Helper()
	var identity struct {
		VerifiableAddresses []struct {
			Status string `json:"status"`
		} `json:"verifiable_addresses"`
	}
	getJSON(t, kratosAdmin+"/admin/identities/"+identityID, &identity)
	require.NotEmpty(t, identity.VerifiableAddresses, "인증 주소가 없음")
	return identity.VerifiableAddresses[0].Status
}

// sessionCount는 Kratos 관리 API로 identity의 세션 수를 센다.
func sessionCount(t *testing.T, identityID string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", kratosAdmin+"/admin/identities/"+identityID+"/sessions", nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	var sessions []any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&sessions), "세션 목록: %d", resp.StatusCode)
	return len(sessions)
}

// memberEmail은 실행마다 다른 회원 이메일이다.
func memberEmail() string {
	return "member-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "@example.com"
}

// newMember는 Envoy로 API 플로우 비밀번호 가입을 제출하고 메일로 받은 코드로 이메일 인증을 마쳐 pw로 로그인하는 회원을 만들고
// 그 이메일을 반환한다.
func newMember(t *testing.T, pw string) string {
	t.Helper()
	email := memberEmail()
	verifyEmail(t, email, register(t, email, pw))
	return email
}

// verificationRequired는 resp가 세션 토큰 없는 403 session_verified_address_required 응답인지 검사하고 응답의
// continue_with에 있는 새 이메일 인증 플로우 id를 반환한다.
func verificationRequired(t *testing.T, resp reply) string {
	t.Helper()
	var refusal struct {
		Error struct {
			ID      string `json:"id"`
			Details struct {
				ContinueWith []struct {
					Flow struct {
						ID string `json:"id"`
					} `json:"flow"`
				} `json:"continue_with"`
			} `json:"details"`
		} `json:"error"`
	}
	require.Equal(t, 403, resp.status, "로그인 응답: %s", resp.body)
	require.Empty(t, sessionToken(resp.body), "로그인 응답: %s", resp.body)
	require.NoError(t, json.Unmarshal([]byte(resp.body), &refusal), "로그인 응답: %s", resp.body)
	require.Equal(t, "session_verified_address_required", refusal.Error.ID, "로그인 응답: %s", resp.body)
	require.Len(t, refusal.Error.Details.ContinueWith, 1, "로그인 응답: %s", resp.body)
	return refusal.Error.Details.ContinueWith[0].Flow.ID
}

// register는 Envoy로 API 플로우 비밀번호 가입을 제출하고 응답의 continue_with에 있는 이메일 인증 플로우 id를 반환한다.
// 응답에 세션 토큰이 있으면 실패한다.
func register(t *testing.T, email, pw string) string {
	t.Helper()
	resp := submit(t, "/identity/self-service/registration?flow="+newFlow(t, "registration"), nil,
		`{"method":"password","traits":{"email":"`+email+`"},"password":"`+pw+`"}`)
	var result struct {
		ContinueWith []struct {
			Action string `json:"action"`
			Flow   struct {
				ID string `json:"id"`
			} `json:"flow"`
		} `json:"continue_with"`
	}
	require.Equal(t, 200, resp.status, "가입 응답: %s", resp.body)
	require.Empty(t, sessionToken(resp.body), "가입 응답: %s", resp.body)
	require.NoError(t, json.Unmarshal([]byte(resp.body), &result), "가입 응답: %s", resp.body)
	require.Len(t, result.ContinueWith, 1, "가입 응답: %s", resp.body)
	require.Equal(t, "show_verification_ui", result.ContinueWith[0].Action, "가입 응답: %s", resp.body)
	require.NotEmpty(t, result.ContinueWith[0].Flow.ID, "가입 응답: %s", resp.body)
	return result.ContinueWith[0].Flow.ID
}

// verifyEmail은 email로 온 인증 플로우 flow의 이메일 인증 코드(메일의 링크에 flow=<id>가 들어 있다)를 Envoy로 그 플로우에
// 제출하고 인증이 완료되었는지 검사한다.
func verifyEmail(t *testing.T, email, flow string) {
	t.Helper()
	code := mailCode(t, email, verificationMail, "flow="+flow, nil)
	resp := submit(t, "/identity/self-service/verification?flow="+flow, nil, `{"method":"code","code":"`+code+`"}`)
	require.Equal(t, 200, resp.status, "인증 코드 제출 응답: %s", resp.body)
	require.Contains(t, resp.body, `"state":"passed_challenge"`, "인증 코드 제출 응답")
}

// loginToken은 Envoy로 email과 password의 API 플로우 비밀번호 로그인을 제출해 받은 세션 토큰을 반환한다.
func loginToken(t *testing.T, email string) string {
	t.Helper()
	resp := submit(t, "/identity/self-service/login?flow="+newFlow(t, "login"), nil,
		`{"method":"password","identifier":"`+email+`","password":"`+password+`"}`)
	token := sessionToken(resp.body)
	require.Equal(t, 200, resp.status, "로그인 응답: %s", resp.body)
	require.NotEmpty(t, token, "로그인 응답: %s", resp.body)
	return token
}

// recoverySession은 email로 복구 코드를 요청하고, Kratos courier가 SMTP로 보낸 코드를 제출해 받은 세션 토큰과 설정 플로우
// id를 돌려준다.
func recoverySession(t *testing.T, email string) (recoveryToken, settingsFlow string) {
	t.Helper()
	flow := newFlow(t, "recovery")
	// 복구 메일에는 플로우 id가 없으므로 요청 전에 받은 복구 메일을 제외하고 새 메일 하나를 읽는다
	before := mailIDs(t, email, recoveryMail)
	sent := submit(t, "/identity/self-service/recovery?flow="+flow, nil, `{"method":"code","email":"`+email+`"}`)
	require.Equal(t, 200, sent.status, "복구 코드 요청 응답: %s", sent.body)
	code := mailCode(t, email, recoveryMail, "", before)
	recovered := submit(t, "/identity/self-service/recovery?flow="+flow, nil, `{"method":"code","code":"`+code+`"}`)
	var result struct {
		ContinueWith []struct {
			Action          string `json:"action"`
			OrySessionToken string `json:"ory_session_token"`
			Flow            struct {
				ID string `json:"id"`
			} `json:"flow"`
		} `json:"continue_with"`
	}
	require.NoError(t, json.Unmarshal([]byte(recovered.body), &result))
	for _, c := range result.ContinueWith {
		switch c.Action {
		case "set_ory_session_token":
			recoveryToken = c.OrySessionToken
		case "show_settings_ui":
			settingsFlow = c.Flow.ID
		}
	}
	t.Logf("복구 코드 제출 응답 %d, 설정 플로우 %q", recovered.status, settingsFlow)
	require.NotEmpty(t, recoveryToken, "복구 코드 제출 응답: %d %s", recovered.status, recovered.body)
	require.NotEmpty(t, settingsFlow, "복구 코드 제출 응답: %d %s", recovered.status, recovered.body)
	return recoveryToken, settingsFlow
}
