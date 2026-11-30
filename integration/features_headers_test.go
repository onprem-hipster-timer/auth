//go:build integration

package integration

import (
	"net/http"
	"slices"
	"testing"
)

func TestEnvoyWithFeaturesPolicyForwardHeaders(t *testing.T) {
	env := startPolicy(t)

	t.Run("KRATOS_FORWARD_HEADERS에 지정한 True-Client-Ip만 Kratos로 전달하고 나머지 클라이언트 주소 헤더는 제거한다", func(t *testing.T) {
		resp := send(t, "GET", "/identity/sessions/whoami", http.Header{
			"X-Forwarded-For":  {"203.0.113.9"},
			"True-Client-Ip":   {"203.0.113.10"},
			"X-Real-Ip":        {"203.0.113.11"},
			"Cf-Connecting-Ip": {"203.0.113.12"},
			"Cf-Ipcity":        {"c"},
			"Cf-Ipcountry":     {"k"},
		}, "")
		got := env.kratos.take()
		if resp.status != 200 || len(got) != 1 || !slices.Equal(got[0].header.Values("True-Client-Ip"), []string{"203.0.113.10"}) {
			t.Fatalf("응답 %d, Kratos가 받은 요청: %+v", resp.status, got)
		}
		for _, name := range []string{"X-Forwarded-For", "X-Real-Ip", "Cf-Connecting-Ip", "Cf-Ipcity", "Cf-Ipcountry"} {
			if v, ok := got[0].header[name]; ok {
				t.Errorf("%s가 전달됨: %q", name, v)
			}
		}
	})
}
