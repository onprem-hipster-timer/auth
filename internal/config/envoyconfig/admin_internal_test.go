package envoyconfig

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

func TestPublicAdminPrefix(t *testing.T) {
	jwt := &AdminJWT{Issuer: "https://issuer.example.com", JWKSURI: "https://issuer.example.com/jwks", Audience: "a", Subjects: []string{"s"}}
	for name, s := range map[string]Settings{
		"기본 설정":         {},
		"관리 리스너만 켠 설정":  {AdminListener: true},
		"관리 경로를 설정한 설정": {AdminListener: true, AdminJWT: jwt},
	} {
		t.Run(name+"의 공개 리스너는 Kratos 경로보다 앞에서 관리 접두사 하위 요청에 대소문자 구분 없이 404로 응답한다", func(t *testing.T) {
			for _, r := range routes(s).GetVirtualHosts()[0].GetRoutes() {
				match := r.GetMatch()
				require.NotEqual(t, layout.IdentityPrefix, match.GetPrefix(), "Kratos 경로가 404 경로보다 앞에 있음")
				if match.GetPrefix() == layout.AdminPrefix && len(match.GetHeaders()) == 0 {
					require.NotNil(t, match.GetCaseSensitive(), "경로 %v", r)
					require.False(t, match.GetCaseSensitive().GetValue(), "경로 %v", r)
					require.Equal(t, uint32(http.StatusNotFound), r.GetDirectResponse().GetStatus(), "경로 %v", r)
					return
				}
			}
			require.Fail(t, "404 경로가 없음")
		})
	}
}
