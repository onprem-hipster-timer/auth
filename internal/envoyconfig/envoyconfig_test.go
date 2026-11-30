package envoyconfig_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/onprem-hipster-timer/auth/internal/envoyconfig"
)

func TestRenderMatchesDeploy(t *testing.T) {
	t.Run("생성한 설정이 저장소의 deploy/envoy.json과 같다", func(t *testing.T) {
		want, err := os.ReadFile("../../deploy/envoy.json")
		if err != nil {
			t.Fatal(err)
		}
		got, err := envoyconfig.Render(envoyconfig.Settings{})
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatal("deploy/envoy.json이 생성 결과와 다르다. go run ./cmd/envoyconfig deploy/envoy.json으로 다시 만든다")
		}
	})
}

// variantsDir가 비어 있지 않으면 TestVariants가 variants의 설정을 <이름>.json으로 쓴다. 통합 테스트의 envoy-variants가
// 이 파일을 Envoy 이미지로 검사한다(integration/compose.yaml).
var variantsDir = flag.String("variants", "", "환경 변수 조합별 설정을 쓸 디렉터리")

// variants는 envoy --mode validate로 검사할 설정 조합이다.
var variants = map[string]envoyconfig.Settings{
	"default": {},
	"origin":  {OriginHeader: "x-origin-verify", OriginValue: "variant-origin-value"},
	"cors":    {CORSOrigins: []string{"https://app.example.com", "http://localhost:3100"}},
	"origin-cors": {
		OriginHeader: "x-origin-verify", OriginValue: "variant-origin-value",
		CORSOrigins: []string{"https://app.example.com"},
	},
	"forward-headers": {ForwardHeaders: map[string]bool{"true-client-ip": true, "x-forwarded-for": true}},
	"admin-listener":  {AdminListener: true},
	"admin-jwt-http": {AdminJWT: &envoyconfig.AdminJWT{
		Issuer: "https://issuer.example.com", JWKSURI: "http://127.0.0.1:9100/jwks.json", Audience: "auth-admin", Subjects: []string{"a", "b"},
	}},
	"admin-jwt-https": {AdminJWT: &envoyconfig.AdminJWT{
		Issuer: "https://issuer.example.com", JWKSURI: "https://issuer.example.com/.well-known/jwks.json", Audience: "auth-admin",
		Subjects: []string{"app-server"},
	}},
	"all": {
		OriginHeader: "x-origin-verify", OriginValue: "variant-origin-value",
		CORSOrigins:    []string{"https://app.example.com"},
		AdminListener:  true,
		ForwardHeaders: map[string]bool{"true-client-ip": true},
		AdminJWT: &envoyconfig.AdminJWT{
			Issuer: "https://issuer.example.com", JWKSURI: "https://issuer.example.com:8443/jwks", Audience: "auth-admin", Subjects: []string{"a"},
		},
	},
}

func TestVariants(t *testing.T) {
	for name, s := range variants {
		t.Run(name+" 조합의 설정은 JSON 객체로 생성된다", func(t *testing.T) {
			out, err := envoyconfig.Render(s)
			if err != nil {
				t.Fatal(err)
			}
			var parsed map[string]any
			if err := json.Unmarshal(out, &parsed); err != nil {
				t.Fatal(err)
			}
			if *variantsDir != "" {
				if err := os.WriteFile(filepath.Join(*variantsDir, name+".json"), out, 0o644); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
