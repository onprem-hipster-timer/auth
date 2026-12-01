package main

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// requiredEnv는 config가 요구하는 값(requiredEnvVars)이다.
var requiredEnv = map[string]string{
	"AUTH_PUBLIC_URL": "https://auth.example.com", "DATABASE_URL": "postgres://user:pw@db:5432",
	"KRATOS_SECRETS_DEFAULT": "default-secret-16", "KRATOS_SECRETS_COOKIE": "cookie-secret-016",
	"KRATOS_SECRETS_CIPHER": strings.Repeat("c", 32), "HYDRA_SECRETS_SYSTEM": "system-secret-016",
	"KRATOS_SMTP_URI": "smtps://user:pw@smtp.example.com:465/",
}

func TestWriteConfigRequired(t *testing.T) {
	for _, v := range requiredEnvVars {
		t.Run(v.Name+"가 비어 있으면 파일을 쓰지 않고 그 이름을 적은 오류를 반환한다", func(t *testing.T) {
			clearConfigEnv(t)
			t.Setenv(v.Name, "")
			dir := t.TempDir()
			require.EqualError(t, writeConfig(dir, environmentPaths{}), v.Name+" 값이 필요함")
			entries, _ := os.ReadDir(dir)
			require.Empty(t, entries)
		})
	}
}
