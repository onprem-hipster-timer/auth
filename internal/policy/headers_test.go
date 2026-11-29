package policy

import (
	"maps"
	"testing"
)

func TestParseForwardHeaders(t *testing.T) {
	t.Run("쉼표로 나눈 이름을 앞뒤 공백 없이 소문자로 읽는다", func(t *testing.T) {
		got, err := ParseForwardHeaders(" X-Client-IP ,user-agent")
		if err != nil || !maps.Equal(got, map[string]bool{"x-client-ip": true, "user-agent": true}) {
			t.Fatalf("%v, %v", got, err)
		}
	})
	for _, value := range []string{"", "  "} {
		t.Run("빈 값 "+`"`+value+`"`+"은 빈 집합이다", func(t *testing.T) {
			if got, err := ParseForwardHeaders(value); err != nil || len(got) != 0 {
				t.Fatalf("%v, %v", got, err)
			}
		})
	}
	for _, value := range []string{"x-a,,x-b", "x-a,", ":path", ":authority", "x a", "x-a,Connection", "Transfer-Encoding", "upgrade", "te", "keep-alive", "proxy-authorization"} {
		t.Run(value+"은 오류다", func(t *testing.T) {
			if got, err := ParseForwardHeaders(value); err == nil {
				t.Fatalf("오류가 아님: %v", got)
			}
		})
	}
}

func TestParseClientIPHeader(t *testing.T) {
	cases := []struct{ value, want string }{
		{"", ""},
		{"X-Client-IP", "x-client-ip"},
		{" x-forwarded-for ", "x-forwarded-for"},
	}
	for _, c := range cases {
		t.Run(`"`+c.value+`"은 `+`"`+c.want+`"`+"이다", func(t *testing.T) {
			if got, err := ParseClientIPHeader(c.value); err != nil || got != c.want {
				t.Fatalf("%q, %v", got, err)
			}
		})
	}
	for _, value := range []string{":authority", "x client ip", "x-a,x-b"} {
		t.Run(value+"은 오류다", func(t *testing.T) {
			if _, err := ParseClientIPHeader(value); err == nil {
				t.Fatal("오류가 아님")
			}
		})
	}
}
