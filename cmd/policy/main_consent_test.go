package main

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWriteConfigConsentEnv(t *testing.T) {
	for _, c := range []struct{ name, value, why string }{
		{"CONSENT_UI_URL", "/consent", "http, https 주소가 아니면"},
		{"HEALTH_READY_TIMEOUT", "0s", "0이면"},
		{"HEALTH_READY_TIMEOUT", "31s", "30초보다 길면"},
	} {
		t.Run(c.name+"가 "+c.why+" writeConfig는 파일을 쓰지 않는다", func(t *testing.T) {
			clearConfigEnv(t)
			t.Setenv(c.name, c.value)
			dir := t.TempDir()
			err := writeConfig(dir, environmentPaths{})
			require.Error(t, err)
			require.Contains(t, err.Error(), c.name)
			entries, _ := os.ReadDir(dir)
			require.Empty(t, entries)
		})
	}
}
