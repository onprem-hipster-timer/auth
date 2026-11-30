package operatorenv_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/operatorenv"
)

func TestCheckManaged(t *testing.T) {
	for _, c := range []struct{ line, name, managed string }{
		{"DSN=postgres://u:s3cret@db/shared", "DSN", "DSN"},
		{"dsn=postgres://u:s3cret@db/shared", "dsn", "DSN"},
		{"SECRETS_DEFAULT=s3cret-s3cret-s3cret", "SECRETS_DEFAULT", "SECRETS_DEFAULT"},
		{`SECRETS={"default":["s3cret-s3cret-s3cret"]}`, "SECRETS", "SECRETS_DEFAULT"},
		{"secrets.default.0=s3cret-s3cret-s3cret", "secrets.default.0", "SECRETS_DEFAULT"},
	} {
		t.Run(c.line+"은 값을 담지 않고 거절한다", func(t *testing.T) {
			err := checkContent(t, c.line+"\n")
			require.EqualError(t, err, "kratos.env의 "+c.name+": deploy/compose.yaml이 정하는 설정("+c.managed+")을 바꾸므로 쓸 수 없음")
			require.NotContains(t, err.Error(), "s3cret")
		})
	}
}

func TestCheckAllowed(t *testing.T) {
	t.Run("일곱 유효 시간과 그 밖의 설정은 통과한다", func(t *testing.T) {
		require.NoError(t, checkContent(t, `SESSION_LIFESPAN=2h
SESSION_EARLIEST_POSSIBLE_EXTEND=1h
SELFSERVICE_FLOWS_LOGIN_LIFESPAN=7m
SELFSERVICE_FLOWS_REGISTRATION_LIFESPAN=8m
SELFSERVICE_FLOWS_RECOVERY_LIFESPAN=20m
SELFSERVICE_METHODS_CODE_CONFIG_LIFESPAN=20m
SELFSERVICE_FLOWS_SETTINGS_PRIVILEGED_SESSION_MAX_AGE=5m
SELFSERVICE_FLOWS_RECOVERY_ENABLED=true
LOG_LEVEL=${LEVEL:-info}
COURIER_SMTP_FROM_ADDRESS="auth@example.com" # 보내는 주소
`))
	})
	t.Run("설정 키와 앞부분만 문자열로 겹치는 이름은 통과한다", func(t *testing.T) {
		require.NoError(t, checkContent(t, "SELFSERVICE_FLOWS_RECOVERY_USER=x\nDSNX=x\n"))
	})
}

func TestCheckDuplicates(t *testing.T) {
	t.Run("같은 설정을 가리키는 두 이름은 거절한다", func(t *testing.T) {
		err := checkContent(t, "SESSION_LIFESPAN=2h\nsession.lifespan=3h\n")
		require.EqualError(t, err, "kratos.env의 SESSION_LIFESPAN와 session.lifespan가 같은 설정(session.lifespan)을 가리킴")
	})
	t.Run("같은 이름을 두 번 적으면 마지막 값을 쓴다", func(t *testing.T) {
		require.NoError(t, checkContent(t, "SESSION_LIFESPAN=2h\nSESSION_LIFESPAN=3h\n"))
	})
}

func TestCheckTogether(t *testing.T) {
	const together = "kratos.env는 SELFSERVICE_FLOWS_RECOVERY_LIFESPAN와 SELFSERVICE_METHODS_CODE_CONFIG_LIFESPAN를 함께 같은 값으로 설정해야 함"
	for name, content := range map[string]string{
		"복구 플로우 유효 시간만":   "SELFSERVICE_FLOWS_RECOVERY_LIFESPAN=20m\n",
		"코드 유효 시간만":       "selfservice_methods_code_config_lifespan=20m\n",
		"두 값이 다르면":        "SELFSERVICE_FLOWS_RECOVERY_LIFESPAN=20m\nSELFSERVICE_METHODS_CODE_CONFIG_LIFESPAN=15m\n",
		"기간이 아닌 두 값이 다르면": "SELFSERVICE_FLOWS_RECOVERY_LIFESPAN=a\nSELFSERVICE_METHODS_CODE_CONFIG_LIFESPAN=b\n",
	} {
		t.Run(name+" 설정하면 거절한다", func(t *testing.T) {
			require.EqualError(t, checkContent(t, content), together)
		})
	}
	t.Run("표기가 달라도 같은 기간이면 통과한다", func(t *testing.T) {
		require.NoError(t, checkContent(t, "SELFSERVICE_FLOWS_RECOVERY_LIFESPAN=20m\nSELFSERVICE_METHODS_CODE_CONFIG_LIFESPAN=1200s\n"))
	})
	for name, content := range map[string]string{
		"변수 참조로 적으면":   "SELFSERVICE_FLOWS_RECOVERY_LIFESPAN=${CODE}\nSELFSERVICE_METHODS_CODE_CONFIG_LIFESPAN=${CODE}\n",
		"값 없이 이름만 적으면": "SELFSERVICE_FLOWS_RECOVERY_LIFESPAN\nSELFSERVICE_METHODS_CODE_CONFIG_LIFESPAN\n",
	} {
		t.Run(name+" 거절한다", func(t *testing.T) {
			require.EqualError(t, checkContent(t, content), "kratos.env의 SELFSERVICE_FLOWS_RECOVERY_LIFESPAN는 변수 참조 없이 값을 적어야 함")
		})
	}
	t.Run("짝의 상위 객체 이름은 거절한다", func(t *testing.T) {
		err := checkContent(t, `SELFSERVICE_METHODS_CODE_CONFIG={"lifespan":"1h"}`+"\n")
		require.EqualError(t, err, "kratos.env의 SELFSERVICE_METHODS_CODE_CONFIG: 함께 설정하는 SELFSERVICE_METHODS_CODE_CONFIG_LIFESPAN를 포함하므로 쓸 수 없음")
	})
	t.Run("작은따옴표로 감싼 값은 변수 참조로 보지 않는다", func(t *testing.T) {
		require.NoError(t, checkContent(t, "SELFSERVICE_FLOWS_RECOVERY_LIFESPAN='20m'\nSELFSERVICE_METHODS_CODE_CONFIG_LIFESPAN=\"20m\"\n"))
	})
}

func TestKeys(t *testing.T) {
	t.Run("객체가 아닌 값이 있는 키를 정렬해 돌려준다", func(t *testing.T) {
		keys, err := operatorenv.Keys([]byte(`{"serve":{"public":{"port":1,"host":"h"}},"identity":{"schemas":[{"id":"x"}]},"flag":true}`))
		require.NoError(t, err)
		require.Equal(t, []string{"flag", "identity.schemas", "serve.public.host", "serve.public.port"}, keys)
	})
	t.Run("JSON 객체가 아니면 오류다", func(t *testing.T) {
		_, err := operatorenv.Keys([]byte(`[]`))
		require.Error(t, err)
	})
}
