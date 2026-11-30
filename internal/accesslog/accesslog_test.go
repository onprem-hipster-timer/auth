package accesslog

import (
	"bytes"
	"testing"
	"time"
)

func TestWrite(t *testing.T) {
	t.Run("기록은 audit, event, identity_id, ip, at 순서의 JSON 한 줄이다", func(t *testing.T) {
		var out bytes.Buffer
		if err := Write(&out, "login", "identity-1", "203.0.113.1", time.Date(2026, 11, 29, 1, 2, 3, 456789000, time.UTC)); err != nil {
			t.Fatal(err)
		}
		want := `{"audit":"account_access","event":"login","identity_id":"identity-1","ip":"203.0.113.1","at":"2026-11-29T01:02:03.456789+00:00"}` + "\n"
		if out.String() != want {
			t.Fatalf("기록: %q", out.String())
		}
	})
	t.Run("IP가 비면 null이고, 마이크로초가 0이면 소수 자리를 쓰지 않으며, 다른 시간대도 UTC로 쓴다", func(t *testing.T) {
		var out bytes.Buffer
		if err := Write(&out, "registration", "identity-2", "", time.Date(2026, 11, 29, 10, 2, 3, 999, time.FixedZone("KST", 9*3600))); err != nil {
			t.Fatal(err)
		}
		want := `{"audit":"account_access","event":"registration","identity_id":"identity-2","ip":null,"at":"2026-11-29T01:02:03+00:00"}` + "\n"
		if out.String() != want {
			t.Fatalf("기록: %q", out.String())
		}
	})
	t.Run("마이크로초는 여섯 자리를 채운다", func(t *testing.T) {
		if got := isoformat(time.Date(2026, 1, 2, 3, 4, 5, 120000000, time.UTC)); got != "2026-01-02T03:04:05.120000+00:00" {
			t.Fatalf("at: %q", got)
		}
	})
}
