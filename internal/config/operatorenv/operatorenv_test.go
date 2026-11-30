package operatorenv_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/operatorenv"
)

var rules = operatorenv.Rules{
	Fixed:    []string{"selfservice.flows.recovery.use", "selfservice.flows.login.after.password.hooks", "oauth2_provider.url"},
	Managed:  []string{"DSN", "SECRETS_DEFAULT"},
	Together: [][2]string{{"selfservice.flows.recovery.lifespan", "selfservice.methods.code.config.lifespan"}},
}

// checkContent는 content를 담은 kratos.env를 rules로 검사한다.
func checkContent(t *testing.T, content string) error {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kratos.env")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return operatorenv.Check(path, rules)
}

func TestCheckFile(t *testing.T) {
	t.Run("파일이 없으면 통과한다", func(t *testing.T) {
		require.NoError(t, operatorenv.Check(filepath.Join(t.TempDir(), "kratos.env"), rules))
	})
	t.Run("파일 자리에 디렉터리가 있으면 거절한다", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "kratos.env")
		require.NoError(t, os.Mkdir(path, 0o700))
		require.EqualError(t, operatorenv.Check(path, rules), path+"가 파일이 아님")
	})
	t.Run("빈 파일과 주석만 있는 파일은 통과한다", func(t *testing.T) {
		require.NoError(t, checkContent(t, ""))
		require.NoError(t, checkContent(t, "# SELFSERVICE_FLOWS_RECOVERY_USE=link\n\n#DSN=x\n"))
	})
	for name, content := range map[string]string{
		"이름에 공백이 있는 줄":  "SESSION LIFESPAN=s3cret\n",
		"이름에 쓸 수 없는 문자": "SESSION$LIFESPAN=s3cret\n",
		"닫히지 않은 따옴표":    "SESSION_LIFESPAN=\"s3cret\n",
		"이름이 없는 줄":      "=s3cret\n",
		"닫히지 않은 변수 참조":  "SESSION_LIFESPAN=${s3cret\n",
	} {
		t.Run(name+"이 있으면 내용을 담지 않은 오류로 거절한다", func(t *testing.T) {
			err := checkContent(t, content)
			require.EqualError(t, err, "kratos.env를 env_file 형식으로 읽을 수 없음")
		})
	}
}

func TestCheckFixed(t *testing.T) {
	for _, c := range []struct{ name, line, key string }{
		{"설정 키와 같은 이름", "SELFSERVICE_FLOWS_RECOVERY_USE=link", "selfservice.flows.recovery.use"},
		{"소문자 이름", "selfservice_flows_recovery_use=link", "selfservice.flows.recovery.use"},
		{"점으로 이은 이름", "selfservice.flows.recovery.use=link", "selfservice.flows.recovery.use"},
		{"_와 .을 섞은 이름", "SelfService.Flows_Recovery.USE=link", "selfservice.flows.recovery.use"},
		{"export를 붙인 줄", "export SELFSERVICE_FLOWS_RECOVERY_USE=link", "selfservice.flows.recovery.use"},
		{"값 없이 이름만 적은 줄", "SELFSERVICE_FLOWS_RECOVERY_USE", "selfservice.flows.recovery.use"},
		{"YAML 꼴의 줄", "SELFSERVICE_FLOWS_RECOVERY_USE: link", "selfservice.flows.recovery.use"},
		{"상위 객체 이름", `SELFSERVICE_FLOWS_RECOVERY={"use":"link"}`, "selfservice.flows.recovery.use"},
		{"최상위 객체 이름", `SELFSERVICE={}`, "selfservice.flows.recovery.use"},
		{"목록 안 항목의 이름", "SELFSERVICE_FLOWS_LOGIN_AFTER_PASSWORD_HOOKS_0_HOOK=session", "selfservice.flows.login.after.password.hooks"},
		{"목록 이름", `SELFSERVICE_FLOWS_LOGIN_AFTER_PASSWORD_HOOKS=[]`, "selfservice.flows.login.after.password.hooks"},
		{"키 안의 _를 .으로 적은 이름", "OAUTH2.PROVIDER.URL=http://x", "oauth2_provider.url"},
		{"키 안에 _가 있는 상위 객체 이름", `OAUTH2_PROVIDER={"url":"http://x"}`, "oauth2_provider.url"},
	} {
		t.Run(c.name+"("+c.line+")은 그 변수와 설정 키를 적어 거절한다", func(t *testing.T) {
			name := c.line
			for i, r := range c.line {
				if r == '=' || r == ':' {
					name = c.line[:i]
					break
				}
			}
			if rest, ok := cutExport(name); ok {
				name = rest
			}
			err := checkContent(t, "# 주석\n"+c.line+"\n")
			require.EqualError(t, err, "kratos.env의 "+name+": config가 정하는 설정("+c.key+")을 바꾸므로 쓸 수 없음")
		})
	}
}

// cutExport는 export 를 뗀 이름이다.
func cutExport(name string) (string, bool) {
	const prefix = "export "
	if len(name) > len(prefix) && name[:len(prefix)] == prefix {
		return name[len(prefix):], true
	}
	return name, false
}
