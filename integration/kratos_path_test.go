//go:build integration

package integration

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnvoyWithKratosPathSpellings(t *testing.T) {
	startKratosPolicy(t)
	email := newMember(t, newPassword)

	// 쿼리 문자열의 x=1은 로그인 제출 검사에 걸린다. 검사하는 표기는 policy 서비스가 400으로 답하고, 퍼센트 인코딩한 슬래시가
	// 있는 표기는 Envoy가 본문 없는 400으로 답한다. 그 밖에 검사하지 않고 넘기는 표기는 Kratos가 로그인 제출로 처리하지 않거나
	// Kratos에 닿지 않아야 한다(세션 토큰도 플로우도 돌려주지 않는다)
	const checked, refused, unprocessed = "policy 서비스가 400으로 거절한다", "Envoy가 본문 없는 400으로 응답한다", "로그인 제출로 처리되지 않는다"
	spellings := []struct{ path, want string }{
		{"/identity/self-service/login", checked},
		{"/identity/self-service/login/", checked},
		{"/identity/Self-Service/Login", checked},
		{"/identity/self-service/%6cogin", checked},
		{"/identity/%2e%2e/identity/self-service/login", checked},
		{"/identity//self-service/login", checked},
		{"/identity/self-service//login", checked},
		{"/identity/self-service/login%2F", refused},
		{"/identity/self-service/login;a=b", unprocessed},
		{"/identity/self-service/login/..%2Flogin", refused},
		{"//identity/self-service/login", checked},
		{"/Identity/self-service/login", unprocessed},
	}
	for _, s := range spellings {
		t.Run(s.path+"로 맞는 비밀번호와 flow 밖의 쿼리 키를 보내면 "+s.want, func(t *testing.T) {
			flow := newFlow(t, "login")
			resp := submit(t, s.path+"?flow="+flow+"&x=1", nil,
				`{"method":"password","identifier":"`+email+`","password":"`+newPassword+`"}`)
			t.Logf("%s → %d Location=%q %s", s.path, resp.status, resp.header.Get("Location"), resp.body)
			byPolicy := resp.status == 400 && resp.body == unreadableBodyJSON
			processed := sessionToken(resp.body) != "" || strings.Contains(resp.body, flow)
			require.Equal(t, s.want == checked, byPolicy, "policy 거절, Kratos 처리 %v: %d %s", processed, resp.status, resp.body)
			require.False(t, processed, "Kratos 처리: %d %s", resp.status, resp.body)
			if s.want == refused {
				requireRefusedPath(t, resp)
			}
		})
	}
}
