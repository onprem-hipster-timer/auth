package kratosconfig_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// composeService는 deploy/compose.yaml의 service 서비스 항목에서 주석을 뺀 줄과, 그 밖의 주석 아닌 줄 중 service를 담은 줄의 수다.
func composeService(t *testing.T, service string) (lines []string, mentions int) {
	t.Helper()
	compose, err := os.ReadFile("../../../deploy/compose.yaml")
	require.NoError(t, err)
	in := false
	for line := range strings.Lines(string(compose)) {
		line = strings.TrimRight(line, "\n")
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") {
			in = line == "  "+service+":"
		}
		switch {
		case in:
			lines = append(lines, line)
		case strings.Contains(line, service):
			mentions++
		}
	}
	require.NotEmpty(t, lines, "deploy/compose.yaml에 %s 서비스가 없음", service)
	return lines, mentions
}

// configFiles는 lines의 command에서 -c 뒤에 적은 설정 파일이다.
func configFiles(t *testing.T, lines []string) []string {
	t.Helper()
	for _, line := range lines {
		if value, ok := strings.CutPrefix(line, "    command: "); ok {
			var command, files []string
			require.NoError(t, json.Unmarshal([]byte(value), &command), "command %s", value)
			for i, arg := range command {
				if arg == "-c" && i+1 < len(command) {
					files = append(files, command[i+1])
				}
			}
			return files
		}
	}
	require.Fail(t, "command가 없음")
	return nil
}

func TestComposeCleanup(t *testing.T) {
	cleanup, mentions := composeService(t, "kratos-cleanup")
	serve, _ := composeService(t, "kratos")
	t.Run("kratos-cleanup은 kratos 서비스의 설정을 그대로 쓰고 cleanup 프로필로만 실행된다", func(t *testing.T) {
		require.Contains(t, cleanup, "    extends: kratos")
		require.Contains(t, cleanup, "    profiles: [cleanup]")
	})
	t.Run("kratos-cleanup은 kratos와 같은 설정 파일을 같은 순서로 읽는다", func(t *testing.T) {
		require.NotEmpty(t, configFiles(t, serve))
		require.Equal(t, configFiles(t, serve), configFiles(t, cleanup))
	})
	t.Run("kratos-cleanup에 의존하는 서비스가 없다", func(t *testing.T) {
		require.Zero(t, mentions)
	})
}
