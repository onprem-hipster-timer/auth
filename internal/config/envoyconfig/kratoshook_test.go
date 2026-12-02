package envoyconfig_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
)

func TestFromEnvKratosHook(t *testing.T) {
	t.Run("훅 변수가 모두 비어 있으면 훅 리스너를 두지 않는다", func(t *testing.T) {
		setEnv(t, nil)
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.Nil(t, s.KratosHook)
	})
	t.Run("주소 끝의 /를 떼고, 클라이언트 id를 비워 두면 kratos-hook을 쓴다", func(t *testing.T) {
		setEnv(t, map[string]string{"KRATOS_HOOK_URL": " http://app:8000/internal/kratos/hooks/ ", "KRATOS_HOOK_AUDIENCE": "app-kratos-hook"})
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.Equal(t, &envoyconfig.KratosHook{
			URL: "http://app:8000/internal/kratos/hooks", Audience: "app-kratos-hook", ClientID: "kratos-hook",
		}, s.KratosHook)
	})
	t.Run("설정한 클라이언트 id를 읽는다", func(t *testing.T) {
		setEnv(t, map[string]string{
			"KRATOS_HOOK_URL": "https://app.example.com", "KRATOS_HOOK_AUDIENCE": "a", "KRATOS_HOOK_CLIENT_ID": "app.hook_1-x",
		})
		s, err := envoyconfig.FromEnv()
		require.NoError(t, err)
		require.Equal(t, "app.hook_1-x", s.KratosHook.ClientID)
	})
	for _, c := range []struct{ name, url, audience, clientID, want string }{
		{"aud만 비우면", "http://app/hooks", "", "", "KRATOS_HOOK_URL와 KRATOS_HOOK_AUDIENCE는 함께 설정해야 함"},
		{"주소만 비우면", "", "app-kratos-hook", "", "KRATOS_HOOK_URL와 KRATOS_HOOK_AUDIENCE는 함께 설정해야 함"},
		{"주소가 http, https가 아니면", "ftp://app/hooks", "a", "", "KRATOS_HOOK_URL가 사용자 정보, 쿼리 문자열이 없는 http, https 주소가 아님"},
		{"주소에 쿼리 문자열이 있으면", "http://app/hooks?x=1", "a", "", "KRATOS_HOOK_URL가 사용자 정보, 쿼리 문자열이 없는 http, https 주소가 아님"},
		{"주소에 사용자 정보가 있으면", "http://user:pw@app/hooks", "a", "", "KRATOS_HOOK_URL가 사용자 정보, 쿼리 문자열이 없는 http, https 주소가 아님"},
		{"주소에 호스트가 없으면", "http:///hooks", "a", "", "KRATOS_HOOK_URL가 사용자 정보, 쿼리 문자열이 없는 http, https 주소가 아님"},
		{"aud에 공백이 있으면", "http://app/hooks", "app hook", "", "KRATOS_HOOK_AUDIENCE에 공백이 있음"},
		{"클라이언트 id에 /가 있으면", "http://app/hooks", "a", "kratos/hook", "KRATOS_HOOK_CLIENT_ID에 영문자, 숫자, ., _, -가 아닌 글자가 있음"},
		{"클라이언트 id에 셸 문자가 있으면", "http://app/hooks", "a", "a;b", "KRATOS_HOOK_CLIENT_ID에 영문자, 숫자, ., _, -가 아닌 글자가 있음"},
	} {
		t.Run(c.name+" 이유를 적은 오류를 반환한다", func(t *testing.T) {
			setEnv(t, map[string]string{"KRATOS_HOOK_URL": c.url, "KRATOS_HOOK_AUDIENCE": c.audience, "KRATOS_HOOK_CLIENT_ID": c.clientID})
			_, err := envoyconfig.FromEnv()
			require.EqualError(t, err, c.want)
		})
	}
	t.Run("지원하지 않는 KRATOS_HOOK_AUTHORIZATION에 값이 있으면 값을 적지 않은 안내와 함께 오류를 반환한다", func(t *testing.T) {
		setEnv(t, map[string]string{"KRATOS_HOOK_URL": "http://app/hooks", "KRATOS_HOOK_AUDIENCE": "a"})
		t.Setenv("KRATOS_HOOK_AUTHORIZATION", "Bearer hook-secret-1")
		_, err := envoyconfig.FromEnv()
		require.Error(t, err)
		require.Contains(t, err.Error(), "KRATOS_HOOK_AUTHORIZATION는 지원하지 않는 변수임")
		require.NotContains(t, err.Error(), "hook-secret")
	})
}
