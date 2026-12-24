package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/hydraconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/operatorenv"
	"github.com/onprem-hipster-timer/auth/internal/consent"
)

// setOperatorFiles는 운영자 설정 파일 자리를 임시 디렉터리로 바꾸고 kratos, hydra 내용을 쓴다. 내용이 비어 있으면 파일을 만들지 않는다.
func setOperatorFiles(t *testing.T, kratos, hydra string) {
	t.Helper()
	previous := operatorFiles
	t.Cleanup(func() { operatorFiles = previous })
	dir := t.TempDir()
	operatorFiles.kratos, operatorFiles.hydra = filepath.Join(dir, "kratos.env"), filepath.Join(dir, "hydra.env")
	for path, content := range map[string]string{operatorFiles.kratos: kratos, operatorFiles.hydra: hydra} {
		if content != "" {
			require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		}
	}
}

// refusedConfig는 CLIENT_ID_METADATA_ENABLED를 켜고 운영자 설정 파일 내용으로 writeConfig를 실행해 파일을 쓰지 않았는지 확인하고 오류를 돌려준다.
func refusedConfig(t *testing.T, kratos, hydra string) error {
	t.Helper()
	clearConfigEnv(t)
	t.Setenv("KRATOS_GUEST_SCHEMA_ID", "guest")
	t.Setenv("CLIENT_ID_METADATA_ENABLED", "true")
	t.Setenv("SECOND_FACTOR_ENABLED", "true")
	t.Setenv("TURNSTILE_SECRET_KEY", "key")
	setOperatorFiles(t, kratos, hydra)
	dir := t.TempDir()
	err := writeConfig(dir, environmentPaths{})
	entries, _ := os.ReadDir(dir)
	require.Empty(t, entries, "설정 파일을 썼음")
	return err
}

// envName은 설정 키를 가리키는 환경 변수 이름이다.
func envName(key string) string {
	return strings.ToUpper(strings.ReplaceAll(key, ".", "_"))
}

func TestWriteConfigRefusesSettings(t *testing.T) {
	kratos, err := kratosconfig.Render(kratosconfig.Hooks{SchemaID: "guest"})
	require.NoError(t, err)
	hydra, err := hydraconfig.Render(consent.ClaimNames, clientconfig.Default().ResourceScopes())
	require.NoError(t, err)
	var cases []struct{ file, name, want string }
	for file, config := range map[string][]byte{"kratos.env": kratos, "hydra.env": hydra} {
		keys, err := operatorenv.Keys(config)
		require.NoError(t, err)
		require.NotEmpty(t, keys)
		for _, key := range keys {
			name := envName(key)
			// 이름이 다른 키의 이름으로 시작하면 앞에 있는 그 키를 적는다
			key = keys[slices.IndexFunc(keys, func(k string) bool { return strings.HasPrefix(name, envName(k)) })]
			cases = append(cases, struct{ file, name, want string }{file, name, file + "의 " + name + ": config가 정하는 설정(" + key + ")을 바꾸므로 쓸 수 없음"})
		}
	}
	for file, names := range map[string][]string{"kratos.env": kratosconfig.ComposeEnvironment, "hydra.env": hydraconfig.ComposeEnvironment} {
		for _, name := range names {
			lower := strings.ToLower(name)
			cases = append(cases, struct{ file, name, want string }{file, lower, file + "의 " + lower + ": auth가 정하는 설정(" + name + ")을 바꾸므로 쓸 수 없음"})
		}
	}
	for _, c := range cases {
		t.Run(c.file+"에 "+c.name+"가 있으면 그 변수와 설정을 적어 거절한다", func(t *testing.T) {
			content := map[string]string{c.file: c.name + "=s3cret\n"}
			err := refusedConfig(t, content["kratos.env"], content["hydra.env"])
			require.EqualError(t, err, c.want)
		})
	}
}

func TestWriteConfigOperatorExamples(t *testing.T) {
	uncomment := func(t *testing.T, path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		var lines []string
		for line := range strings.Lines(string(data)) {
			if rest, ok := strings.CutPrefix(line, "#"); ok && strings.Contains(rest, "=") && !strings.HasPrefix(rest, " ") {
				lines = append(lines, rest)
			}
		}
		require.NotEmpty(t, lines, path)
		return strings.Join(lines, "")
	}
	t.Run("deploy의 kratos.env.example, hydra.env.example의 주석을 지운 설정은 통과한다", func(t *testing.T) {
		clearConfigEnv(t)
		kratos := uncomment(t, "../../deploy/kratos/kratos.env.example")
		require.Equal(t, 13, strings.Count(kratos, "\n"), "kratos.env.example의 설정 수")
		setOperatorFiles(t, kratos, uncomment(t, "../../deploy/hydra/hydra.env.example"))
		require.NoError(t, writeConfig(t.TempDir(), environmentPaths{}))
	})
	t.Run("운영자 설정 파일이 없으면 통과한다", func(t *testing.T) {
		clearConfigEnv(t)
		require.NoError(t, writeConfig(t.TempDir(), environmentPaths{}))
	})
	t.Run("복구 플로우와 코드의 유효 시간을 다르게 두면 거절한다", func(t *testing.T) {
		err := refusedConfig(t, "SELFSERVICE_FLOWS_RECOVERY_LIFESPAN=1h\nSELFSERVICE_METHODS_CODE_CONFIG_LIFESPAN=15m\n", "")
		require.EqualError(t, err, "kratos.env는 SELFSERVICE_FLOWS_RECOVERY_LIFESPAN와 SELFSERVICE_METHODS_CODE_CONFIG_LIFESPAN를 함께 같은 값으로 설정해야 함")
	})
}
