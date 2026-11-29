package envoyconfig

import (
	"net/http"
	"testing"

	"github.com/onprem-hipster-timer/auth/internal/layout"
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
				if match.GetPrefix() == layout.IdentityPrefix {
					t.Fatal("Kratos 경로가 404 경로보다 앞에 있음")
				}
				if match.GetPrefix() == layout.AdminPrefix && len(match.GetHeaders()) == 0 {
					if match.GetCaseSensitive() == nil || match.GetCaseSensitive().GetValue() || r.GetDirectResponse().GetStatus() != http.StatusNotFound {
						t.Fatalf("경로 %v", r)
					}
					return
				}
			}
			t.Fatal("404 경로가 없음")
		})
	}
}
