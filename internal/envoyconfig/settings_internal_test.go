package envoyconfig

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseForwardHeaders(t *testing.T) {
	t.Run("쉼표로 나눈 클라이언트 주소 헤더 이름을 앞뒤 공백 없이 소문자로 읽는다", func(t *testing.T) {
		got, err := parseForwardHeaders(" X-Forwarded-For ,TRUE-client-ip")
		require.NoError(t, err)
		require.Equal(t, map[string]bool{"x-forwarded-for": true, "true-client-ip": true}, got)
	})
	for _, value := range []string{"", "  "} {
		t.Run("빈 값 "+`"`+value+`"`+"은 빈 집합이다", func(t *testing.T) {
			got, err := parseForwardHeaders(value)
			require.NoError(t, err)
			require.Empty(t, got)
		})
	}
	for _, value := range []string{"x-forwarded-for,,x-real-ip", "x-real-ip,", "x-client-ip", "user-agent", ":path", "x-forwarded-for,cookie"} {
		t.Run(value+"은 오류다", func(t *testing.T) {
			got, err := parseForwardHeaders(value)
			require.Error(t, err, "오류가 아님: %v", got)
		})
	}
}
