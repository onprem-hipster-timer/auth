//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func TestEnvoyWithFeaturesPolicyOrigin(t *testing.T) {
	env := startPolicy(t)
	value := envvar.OriginHeaderValue.Value()
	require.NotEmpty(t, originHeader, "ORIGIN_HEADER_NAME이 설정되지 않음")
	require.NotEmpty(t, value, "ORIGIN_HEADER_VALUE가 설정되지 않음")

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
				require.NoError(t, resp.err, "응답 %+v, Kratos %d개, Hydra %d개", resp, len(kratos), len(hydra))
				require.Equal(t, 403, resp.status, "응답 %+v", resp)
				require.NotContains(t, resp.body, value)
				require.Equal(t, before, env.processStreams.Load(), "policy 서비스가 받은 ext_proc 스트림 수")
				require.Empty(t, kratos, "Kratos가 받은 요청")
				require.Empty(t, hydra, "Hydra가 받은 요청")
			})
		}
	}

	t.Run("헤더 없는 /health/alive 요청은 200으로 응답한다", func(t *testing.T) {
		resp := sendRaw(t, "GET", layout.AlivePath, http.Header{}, "")
		require.NoError(t, resp.err, "응답 %+v", resp)
		require.Equal(t, 200, resp.status, "응답 %+v", resp)
	})

	t.Run("값이 같은 헤더를 붙인 요청은 그 헤더를 제거하고 Kratos와 Hydra로 전달한다", func(t *testing.T) {
		header := http.Header{}
		header.Set(originHeader, value)
		kratosResp := sendRaw(t, "GET", "/identity/sessions/whoami", header, "")
		hydraResp := sendRaw(t, "POST", "/oauth2/token", header, "grant_type=x")
		kratos, hydra := env.kratos.take(), env.hydra.take()
		require.Equal(t, 200, kratosResp.status, "Kratos 응답, Hydra 응답 %d, Kratos가 받은 요청 %+v, Hydra가 받은 요청 %+v", hydraResp.status, kratos, hydra)
		require.Equal(t, 200, hydraResp.status, "Hydra 응답, Kratos가 받은 요청 %+v, Hydra가 받은 요청 %+v", kratos, hydra)
		require.Len(t, kratos, 1)
		require.Len(t, hydra, 1)
		require.Nil(t, kratos[0].header.Values(originHeader), "Kratos가 받은 요청 %+v", kratos)
		require.Nil(t, hydra[0].header.Values(originHeader), "Hydra가 받은 요청 %+v", hydra)
	})
}
