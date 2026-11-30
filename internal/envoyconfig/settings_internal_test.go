package envoyconfig

import (
	"maps"
	"testing"
)

func TestParseForwardHeaders(t *testing.T) {
	t.Run("쉼표로 나눈 클라이언트 주소 헤더 이름을 앞뒤 공백 없이 소문자로 읽는다", func(t *testing.T) {
		got, err := parseForwardHeaders(" X-Forwarded-For ,TRUE-client-ip")
		if err != nil || !maps.Equal(got, map[string]bool{"x-forwarded-for": true, "true-client-ip": true}) {
			t.Fatalf("%v, %v", got, err)
		}
	})
	for _, value := range []string{"", "  "} {
		t.Run("빈 값 "+`"`+value+`"`+"은 빈 집합이다", func(t *testing.T) {
			if got, err := parseForwardHeaders(value); err != nil || len(got) != 0 {
				t.Fatalf("%v, %v", got, err)
			}
		})
	}
	for _, value := range []string{"x-forwarded-for,,x-real-ip", "x-real-ip,", "x-client-ip", "user-agent", ":path", "x-forwarded-for,cookie"} {
		t.Run(value+"은 오류다", func(t *testing.T) {
			if got, err := parseForwardHeaders(value); err == nil {
				t.Fatalf("오류가 아님: %v", got)
			}
		})
	}
}
