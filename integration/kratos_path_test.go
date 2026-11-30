//go:build integration

package integration

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithKratosPathSpellings(t *testing.T) {
	startKratosPolicy(t)
	email := newMember(t, newPassword)

	// 쿼리 문자열의 x=1은 로그인 제출 검사에 걸린다. 검사하는 표기는 policy 서비스가 400으로 답하고,
	// 검사하지 않고 넘기는 표기는 Kratos가 로그인 제출로 처리하지 않거나 Kratos에 닿지 않아야 한다(세션 토큰도 플로우도 돌려주지 않는다)
	spellings := []struct {
		path    string
		checked bool
	}{
		{"/identity/self-service/login", true},
		{"/identity/self-service/login/", true},
		{"/identity/Self-Service/Login", true},
		{"/identity/self-service/%6cogin", true},
		{"/identity/%2e%2e/identity/self-service/login", true},
		{"/identity//self-service/login", false},
		{"/identity/self-service//login", false},
		{"/identity/self-service/login%2F", false},
		{"/identity/self-service/login;a=b", false},
		{"/identity/self-service/login/..%2Flogin", false},
		{"//identity/self-service/login", false},
		{"/Identity/self-service/login", false},
	}
	for i, s := range spellings {
		want := map[bool]string{true: "policy 서비스가 400으로 거절한다", false: "로그인 제출로 처리되지 않는다"}[s.checked]
		t.Run(s.path+"로 맞는 비밀번호와 flow 밖의 쿼리 키를 보내면 "+want, func(t *testing.T) {
			flow := newFlow(t, "login")
			// 표기마다 IP를 달리해 같은 식별자의 요청 한도에 닿지 않게 한다
			resp := submit(t, s.path+"?flow="+flow+"&x=1", http.Header{"X-Client-Ip": {"198.51.100." + strconv.Itoa(i+1)}},
				`{"method":"password","identifier":"`+email+`","password":"`+newPassword+`"}`)
			t.Logf("%s → %d Location=%q %s", s.path, resp.status, resp.header.Get("Location"), resp.body)
			refused := resp.status == 400 && resp.body == unreadableBodyJSON
			processed := sessionToken(resp.body) != "" || strings.Contains(resp.body, flow)
			require.Equal(t, s.checked, refused, "policy 거절, Kratos 처리 %v: %d %s", processed, resp.status, resp.body)
			require.False(t, processed, "Kratos 처리: %d %s", resp.status, resp.body)
		})
	}
}
