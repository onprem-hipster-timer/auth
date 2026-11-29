//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"

	"github.com/onprem-hipster-timer/auth/internal/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

func TestEnvoyWithFeaturesPolicyOrigin(t *testing.T) {
	env := startPolicy(t)
	value := policy.OriginHeaderValueEnv.Value()
	if originHeader == "" || value == "" {
		t.Fatal("ORIGIN_HEADER_NAME, ORIGIN_HEADER_VALUE가 설정되지 않음")
	}

	refused := []struct {
		name   string
		values []string
	}{
		{"헤더 없이", nil},
		{"다른 값으로", []string{"other-value"}},
		{"대소문자가 다른 값으로", []string{strings.ToUpper(value)}},
		{"값 뒤에 글자를 붙여", []string{value + "x"}},
		{"다른 값 두 개를 두 줄로", []string{"other-value", value + "x"}},
	}
	for _, path := range []string{"/identity/sessions/whoami", "/oauth2/token"} {
		for _, c := range refused {
			t.Run(c.name+" 보낸 "+path+" 요청은 policy 서비스를 호출하지 않고 403으로 응답하며 전달하지 않는다", func(t *testing.T) {
				before := env.processStreams.Load()
				header := http.Header{}
				if c.values != nil {
					header[http.CanonicalHeaderKey(originHeader)] = c.values
				}
				resp := sendRaw(t, "GET", path, header, "")
				kratos, hydra := env.kratos.take(), env.hydra.take()
				if resp.err != nil || resp.status != 403 || strings.Contains(resp.body, value) ||
					env.processStreams.Load() != before || len(kratos) != 0 || len(hydra) != 0 {
					t.Fatalf("응답 %+v, Kratos %d개, Hydra %d개", resp, len(kratos), len(hydra))
				}
			})
		}
	}

	t.Run("헤더 없는 /healthz 요청은 200으로 응답한다", func(t *testing.T) {
		if resp := sendRaw(t, "GET", layout.HealthPath, http.Header{}, ""); resp.err != nil || resp.status != 200 {
			t.Fatalf("응답 %+v", resp)
		}
	})

	t.Run("값이 같은 헤더를 붙인 요청은 그 헤더를 제거하고 Kratos와 Hydra로 전달한다", func(t *testing.T) {
		header := http.Header{}
		header.Set(originHeader, value)
		kratosResp := sendRaw(t, "GET", "/identity/sessions/whoami", header, "")
		hydraResp := sendRaw(t, "POST", "/oauth2/token", header, "grant_type=x")
		kratos, hydra := env.kratos.take(), env.hydra.take()
		if kratosResp.status != 200 || hydraResp.status != 200 || len(kratos) != 1 || len(hydra) != 1 ||
			kratos[0].header.Values(originHeader) != nil || hydra[0].header.Values(originHeader) != nil {
			t.Fatalf("Kratos 응답 %d, Hydra 응답 %d, Kratos가 받은 요청 %+v, Hydra가 받은 요청 %+v", kratosResp.status, hydraResp.status, kratos, hydra)
		}
	})
}
