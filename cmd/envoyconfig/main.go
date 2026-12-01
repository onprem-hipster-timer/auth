// envoyconfig는 기본 Envoy 부트스트랩 설정(요청 제한만 기본값으로 켠 envoyconfig.Settings)을 만들어 인자로 받은 파일에 쓴다.
//
//	go run ./cmd/envoyconfig deploy/envoy.json
//
// 배포할 때는 policy 이미지가 환경 변수로 읽은 설정으로 같은 생성기를 실행한다(cmd/policy config).
package main

import (
	"log"
	"os"

	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("사용법: envoyconfig <출력 파일>")
	}
	out, err := envoyconfig.Render(envoyconfig.Settings{RateLimit: &envoyconfig.DefaultRateLimit})
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(os.Args[1], out, 0o644); err != nil {
		log.Fatal(err)
	}
}
