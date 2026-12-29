package main

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWriteConfigConsent(t *testing.T) {
	for _, c := range []struct{ name, variable, value string }{
		{"CONSENT_UI_URL이 http, https 주소가 아니면", "CONSENT_UI_URL", "/consent"},
		{"SECOND_FACTOR_EXEMPT_IDENTITIES에 UUID가 아닌 항목이 있으면", "SECOND_FACTOR_EXEMPT_IDENTITIES", "me@example.com"},
	} {
		t.Run(c.name+" writeConfig는 파일을 쓰지 않는다", func(t *testing.T) {
			clearConfigEnv(t)
			t.Setenv(c.variable, c.value)
			dir := t.TempDir()
			err := writeConfig(dir, environmentPaths{})
			require.Error(t, err)
			require.Contains(t, err.Error(), c.variable)
			entries, _ := os.ReadDir(dir)
			require.Empty(t, entries)
		})
	}
}
