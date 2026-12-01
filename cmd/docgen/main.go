// docgen은 문서 사이트가 싣는 값 표를 코드의 상수와 구조, deploy/의 파일에서 만들어 인자로 받은 디렉터리에 쓴다.
// deploy/의 파일은 현재 디렉터리를 저장소 루트로 보고 읽으므로 저장소 루트에서 실행한다.
//
//	go run ./cmd/docgen docs/_generated
package main

import (
	"context"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/onprem-hipster-timer/auth/internal/config/hydraconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// 표에 적는 프로세스 이름.
const (
	envoyName   = "Envoy"
	policyName  = "policy 서비스"
	consentName = "승인 서비스"
)

const header = "<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->\n\n"

func main() {
	if len(os.Args) != 2 {
		log.Fatal("사용법: docgen <출력 디렉터리>")
	}
	files, err := render(os.DirFS("."))
	if err != nil {
		log.Fatal(err)
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(os.Args[1], name), content, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

// render는 파일 이름마다 그 내용이다. root는 저장소 루트다.
func render(root fs.FS) (map[string][]byte, error) {
	dotenvRows, err := dotenv(root)
	if err != nil {
		return nil, err
	}
	files := map[string][][]string{
		"dotenv.md":       dotenvRows,
		"ports.md":        ports(),
		"headers.md":      headers(),
		"paths.md":        paths(),
		"submit-paths.md": submitPaths(),
		"env.md":          env(),
		"envoy.md":        envoy(),
		"health.md":       health(),
		"outbound.md":     outbound(),
		"rate-limits.md":  rateLimits(),
		"turnstile.md":    turnstileValues(),
		"checks.md":       checks(),
		"admin.md":        admin(),
		"responses.md":    responses(),
		"access-log.md":   accessLog(),
	}
	out := map[string][]byte{}
	for name, rows := range files {
		out[name] = []byte(header + table(rows))
	}
	extra, err := kratosExtra()
	if err != nil {
		return nil, err
	}
	out["kratos-extra.md"] = []byte(header + extra)
	hydra, err := hydraconfig.Render()
	if err != nil {
		return nil, err
	}
	out["hydra-extra.md"] = []byte(header + collapsed("Hydra 추가 설정(JSON)", nil, "json", string(hydra)))
	fixed, err := fixedSettings()
	if err != nil {
		return nil, err
	}
	out["fixed-settings.md"] = []byte(header + fixed)
	out["checks-flow.md"] = []byte(header + checksFlow(policy.CheckSteps))
	out["submit-fields.md"] = []byte(header + submitFields())
	out["hook-points.md"] = []byte(header + hookPoints(kratosconfig.HookPoints))
	pkgs, err := goList(context.Background(), root)
	if err != nil {
		return nil, err
	}
	packages, err := packagesDoc(pkgs)
	if err != nil {
		return nil, err
	}
	out["packages.md"] = []byte(header + packages)
	return out, nil
}
