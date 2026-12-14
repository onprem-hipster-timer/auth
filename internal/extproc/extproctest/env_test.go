package extproctest

import (
	"net/http"
	"net/url"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/extproc"
)

// clearServerEnv는 policy 서비스 환경 변수를 필수 값인 AUTH_PUBLIC_URL만 남기고 모두 제거한다(테스트가 끝나면 되돌린다).
func clearServerEnv(t *testing.T) {
	t.Helper()
	for _, v := range envvar.Policy {
		t.Setenv(v.Name, "")
		require.NoError(t, os.Unsetenv(v.Name))
	}
	t.Setenv(envvar.AuthPublicURL.Name, "https://auth.example.com")
}

func TestServerFromEnvError(t *testing.T) {
	for _, c := range []struct {
		name string
		env  map[string]string
		want string
	}{
		{"RATE_LIMIT_ENABLED를 읽을 수 없으면", map[string]string{"RATE_LIMIT_ENABLED": "yes"},
			`RATE_LIMIT_ENABLED를 읽을 수 없음: strconv.ParseBool: parsing "yes": invalid syntax`},
		{"GUEST_ENABLED를 읽을 수 없으면", map[string]string{"GUEST_ENABLED": "on"},
			`GUEST_ENABLED를 읽을 수 없음: strconv.ParseBool: parsing "on": invalid syntax`},
		{"게스트 기능을 켜고 TURNSTILE_SECRET_KEY가 없으면", map[string]string{"GUEST_ENABLED": "true"},
			`GUEST_ENABLED=true에는 TURNSTILE_SECRET_KEY 값이 필요함`},
		{"SECOND_FACTOR_ENABLED를 읽을 수 없으면", map[string]string{"SECOND_FACTOR_ENABLED": "on"},
			`SECOND_FACTOR_ENABLED를 읽을 수 없음: strconv.ParseBool: parsing "on": invalid syntax`},
		{"2단계 인증을 켜고 TURNSTILE_SECRET_KEY가 없으면", map[string]string{"SECOND_FACTOR_ENABLED": "true"},
			`SECOND_FACTOR_ENABLED=true에는 TURNSTILE_SECRET_KEY 값이 필요함`},
		{"URL client_id를 켜고 2단계 인증을 끄면", map[string]string{"CLIENT_ID_METADATA_ENABLED": "true", "TURNSTILE_SECRET_KEY": "key"},
			`CLIENT_ID_METADATA_ENABLED=true에는 SECOND_FACTOR_ENABLED=true가 필요함`},
		{"CLIENT_ID_METADATA_ENABLED를 읽을 수 없으면", map[string]string{"CLIENT_ID_METADATA_ENABLED": "on"},
			`CLIENT_ID_METADATA_ENABLED를 읽을 수 없음: strconv.ParseBool: parsing "on": invalid syntax`},
		{"CLIENT_ID_METADATA_RESOLVER가 http 주소이면", map[string]string{"CLIENT_ID_METADATA_RESOLVER": "http://dns.example.net/dns-query"},
			`CLIENT_ID_METADATA_RESOLVER를 읽을 수 없음: 사용자 정보, 프래그먼트가 없는 https 주소가 아님`},
		{"CLIENT_ID_METADATA_RESOLVER에 사용자 정보가 있으면", map[string]string{"CLIENT_ID_METADATA_RESOLVER": "https://u:p@dns.example.net/dns-query"},
			`CLIENT_ID_METADATA_RESOLVER를 읽을 수 없음: 사용자 정보, 프래그먼트가 없는 https 주소가 아님`},
		{"CLIENT_ID_METADATA_RESOLVER에 프래그먼트가 있으면", map[string]string{"CLIENT_ID_METADATA_RESOLVER": "https://dns.example.net/dns-query#"},
			`CLIENT_ID_METADATA_RESOLVER를 읽을 수 없음: 사용자 정보, 프래그먼트가 없는 https 주소가 아님`},
		{"CLIENT_ID_METADATA_RESOLVER에 호스트가 없으면", map[string]string{"CLIENT_ID_METADATA_RESOLVER": "https:///dns-query"},
			`CLIENT_ID_METADATA_RESOLVER를 읽을 수 없음: 사용자 정보, 프래그먼트가 없는 https 주소가 아님`},
		{"CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER가 http 주소이면",
			map[string]string{"CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER": "http://dns.example.net/dns-query"},
			`CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER를 읽을 수 없음: 사용자 정보, 프래그먼트가 없는 https 주소가 아님`},
		{"CLIENT_ID_METADATA_TRUSTED_CLIENTS에 빈 항목이 있으면",
			map[string]string{"CLIENT_ID_METADATA_TRUSTED_CLIENTS": "https://app.example.com/c.json,"},
			`CLIENT_ID_METADATA_TRUSTED_CLIENTS의 항목 ""를 client_id로 쓸 수 없음: https://로 시작하지 않음`},
		{"CLIENT_ID_METADATA_WRITE_SCOPE가 openid이면", map[string]string{"CLIENT_ID_METADATA_WRITE_SCOPE": "openid"},
			`CLIENT_ID_METADATA_WRITE_SCOPE를 읽을 수 없음: openid는 쓸 수 없음`},
		{"CLIENT_ID_METADATA_OPT_IN_SCOPES에 읽기 scope가 있으면", map[string]string{"CLIENT_ID_METADATA_OPT_IN_SCOPES": "files:share,mcp:read"},
			`CLIENT_ID_METADATA_OPT_IN_SCOPES의 항목 "mcp:read"가 읽기, 쓰기 scope나 앞의 항목과 같음`},
		{"AUTH_PUBLIC_URL이 비어 있으면", map[string]string{"AUTH_PUBLIC_URL": ""}, `AUTH_PUBLIC_URL 값이 필요함`},
		{"MAIL_SUBMIT_HOOK_HEADER에 콜론이 없으면", map[string]string{"MAIL_SUBMIT_HOOK_HEADER": "X-Key"},
			`MAIL_SUBMIT_HOOK_HEADER를 읽을 수 없음: 헤더는 "이름: 값" 꼴이어야 함`},
	} {
		t.Run(c.name+" 이유를 담은 오류를 반환한다", func(t *testing.T) {
			clearServerEnv(t)
			for k, v := range c.env {
				t.Setenv(k, v)
			}
			s, err := extproc.ServerFromEnv()
			require.Error(t, err, "설정 %+v", s)
			require.Equal(t, c.want, err.Error())
		})
	}
}

func TestServerFromEnv(t *testing.T) {
	t.Run("변수가 없으면 식별자 키를 넘기고 게스트 규칙은 끈다", func(t *testing.T) {
		clearServerEnv(t)
		s, err := extproc.ServerFromEnv()
		require.NoError(t, err)
		require.True(t, s.Rules.LimitIdentifiers, "설정 %+v", s)
		require.Nil(t, s.Rules.Guest, "설정 %+v", s)
		require.NotNil(t, s.Courier, "설정 %+v", s)
		require.Nil(t, s.ClientIDs, "설정 %+v", s)
	})
	t.Run("CLIENT_ID_METADATA_ENABLED=true면 client_id가 https 주소인 요청을 다룬다", func(t *testing.T) {
		clearServerEnv(t)
		t.Setenv(envvar.ClientIDMetadataEnabled.Name, "true")
		enableSecondFactor(t)
		s, err := extproc.ServerFromEnv()
		require.NoError(t, err)
		require.NotNil(t, s.ClientIDs, "설정 %+v", s)
	})
	t.Run("CLIENT_ID_METADATA_RESOLVER가 https 주소이면 실행된다", func(t *testing.T) {
		clearServerEnv(t)
		t.Setenv(envvar.ClientIDMetadataEnabled.Name, "true")
		enableSecondFactor(t)
		t.Setenv(envvar.ClientIDMetadataResolver.Name, "https://dns.example.net/dns-query")
		s, err := extproc.ServerFromEnv()
		require.NoError(t, err)
		require.NotNil(t, s.ClientIDs, "설정 %+v", s)
	})
	t.Run("인가 응답의 iss는 AUTH_PUBLIC_URL 뒤에 /를 붙인 값이다", func(t *testing.T) {
		clearServerEnv(t)
		s, err := extproc.ServerFromEnv()
		require.NoError(t, err)
		require.Equal(t, "https://auth.example.com/", s.Issuer)
	})
	t.Run("RATE_LIMIT_ENABLED=false면 식별자 키를 넘기지 않는다", func(t *testing.T) {
		clearServerEnv(t)
		t.Setenv(envvar.RateLimitEnabled.Name, "false")
		s, err := extproc.ServerFromEnv()
		require.NoError(t, err)
		require.False(t, s.Rules.LimitIdentifiers, "설정 %+v", s)
	})
	t.Run("GUEST_ENABLED=true와 TURNSTILE_SECRET_KEY를 설정하면 게스트 규칙을 켠다", func(t *testing.T) {
		clearServerEnv(t)
		t.Setenv(envvar.GuestEnabled.Name, "true")
		t.Setenv(envvar.TurnstileSecretKey.Name, "key")
		s, err := extproc.ServerFromEnv()
		require.NoError(t, err)
		require.NotNil(t, s.Rules.Guest, "설정 %+v", s)
		require.Equal(t, "guest", s.Rules.Guest.SchemaID)
		require.NotNil(t, s.Rules.Turnstile, "설정 %+v", s)
		require.False(t, s.Rules.SecondFactor, "설정 %+v", s)
	})
}

func TestServerFromEnvVerification(t *testing.T) {
	t.Run("SECOND_FACTOR_ENABLED=true와 TURNSTILE_SECRET_KEY를 설정하면 2단계 인증 규칙과 Turnstile 확인을 켠다", func(t *testing.T) {
		clearServerEnv(t)
		enableSecondFactor(t)
		s, err := extproc.ServerFromEnv()
		require.NoError(t, err)
		require.True(t, s.Rules.SecondFactor, "설정 %+v", s)
		require.NotNil(t, s.Rules.Turnstile, "설정 %+v", s)
		require.Nil(t, s.Rules.Guest, "설정 %+v", s)
	})
	t.Run("TURNSTILE_SECRET_KEY만 설정해도 Turnstile 확인을 두고 두 규칙은 끈다", func(t *testing.T) {
		clearServerEnv(t)
		t.Setenv(envvar.TurnstileSecretKey.Name, "key")
		s, err := extproc.ServerFromEnv()
		require.NoError(t, err)
		require.NotNil(t, s.Rules.Turnstile, "설정 %+v", s)
		require.False(t, s.Rules.SecondFactor, "설정 %+v", s)
		require.Nil(t, s.Rules.Guest, "설정 %+v", s)
	})
	t.Run("변수가 없으면 2단계 인증 규칙과 Turnstile 확인이 없다", func(t *testing.T) {
		clearServerEnv(t)
		s, err := extproc.ServerFromEnv()
		require.NoError(t, err)
		require.False(t, s.Rules.SecondFactor, "설정 %+v", s)
		require.Nil(t, s.Rules.Turnstile, "설정 %+v", s)
	})
}

// enableSecondFactor는 2단계 인증과 그에 필요한 TURNSTILE_SECRET_KEY를 켠다.
func enableSecondFactor(t *testing.T) {
	t.Helper()
	t.Setenv(envvar.SecondFactorEnabled.Name, "true")
	t.Setenv(envvar.TurnstileSecretKey.Name, "key")
}

func TestServerFromEnvOwnIssuer(t *testing.T) {
	t.Run("AUTH_PUBLIC_URL 뒤에 /를 붙인 client_id의 인가 요청은 문서를 가져오지 않고 400으로 거절한다", func(t *testing.T) {
		clearServerEnv(t)
		t.Setenv(envvar.AuthPublicURL.Name, "https://auth.example.com/tenant")
		t.Setenv(envvar.ClientIDMetadataEnabled.Name, "true")
		enableSecondFactor(t)
		s, err := extproc.ServerFromEnv()
		require.NoError(t, err)
		_, err = s.ClientIDs.Authorize(t.Context(), "/oauth2/auth?"+url.Values{
			"client_id": {"https://auth.example.com/tenant/"}, "redirect_uri": {"https://app.example.com/cb"}}.Encode())
		require.ErrorContains(t, err, "issuer나 resource와 같음")
		require.Equal(t, http.StatusBadRequest, oauthflow.Status(err))
	})
}
