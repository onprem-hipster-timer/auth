// docgen은 문서 사이트가 싣는 값 표를 코드의 상수와 구조, deploy/의 파일에서 만들어 인자로 받은 디렉터리에 쓴다.
// deploy/의 파일은 현재 디렉터리를 저장소 루트로 보고 읽으므로 저장소 루트에서 실행한다.
//
//	go run ./cmd/docgen docs/_generated
//
// 표는 문서 영역마다 internal 아래 패키지가 만든다: 요청 경로와 대상(routing), 검사와 제출(checks), 설정과 환경 변수(settings),
// 저장소 구조(structure). main은 파일 이름을 정해 쓴다.
package main

import (
	"context"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/onprem-hipster-timer/auth/cmd/docgen/internal/checks"
	"github.com/onprem-hipster-timer/auth/cmd/docgen/internal/docformat"
	"github.com/onprem-hipster-timer/auth/cmd/docgen/internal/routing"
	"github.com/onprem-hipster-timer/auth/cmd/docgen/internal/settings"
	"github.com/onprem-hipster-timer/auth/cmd/docgen/internal/structure"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/hydraconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
	"github.com/onprem-hipster-timer/auth/internal/consent"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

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
	dotenvRows, err := settings.Dotenv(root)
	if err != nil {
		return nil, err
	}
	files := map[string][][]string{
		"dotenv.md":                   dotenvRows,
		"ports.md":                    routing.Ports(),
		"headers.md":                  routing.Headers(),
		"paths.md":                    routing.Paths(),
		"submit-paths.md":             checks.SubmitPaths(),
		"env.md":                      settings.Env(),
		"envoy.md":                    routing.Envoy(),
		"health.md":                   routing.Health(),
		"outbound.md":                 routing.Outbound(),
		"rate-limits.md":              checks.RateLimits(),
		"turnstile.md":                checks.TurnstileValues(),
		"client-id-metadata.md":       checks.ClientIDMetadataValues(),
		"client-id-refused-ranges.md": checks.ClientIDRefusedRanges(),
		"checks.md":                   checks.Checks(),
		"admin.md":                    routing.Admin(),
		"responses.md":                checks.Responses(),
		"access-log.md":               routing.AccessLog(),
		"hook-token.md":               routing.HookToken(),
	}
	out := map[string][]byte{}
	for name, rows := range files {
		out[name] = []byte(docformat.Header + docformat.Table(rows))
	}
	extra, err := settings.KratosExtra()
	if err != nil {
		return nil, err
	}
	out["kratos-extra.md"] = []byte(docformat.Header + extra)
	hydra, err := hydraconfig.Render(consent.ClaimNames, clientconfig.Default().ResourceScopes())
	if err != nil {
		return nil, err
	}
	out["hydra-extra.md"] = []byte(docformat.Header + docformat.Collapsed("Hydra 추가 설정(JSON)", nil, "json", string(hydra)))
	fixed, err := settings.FixedSettings()
	if err != nil {
		return nil, err
	}
	out["fixed-settings.md"] = []byte(docformat.Header + fixed)
	out["checks-flow.md"] = []byte(docformat.Header + checks.Flow(policy.CheckSteps))
	out["submit-fields.md"] = []byte(docformat.Header + checks.SubmitFields())
	out["hook-points.md"] = []byte(docformat.Header + settings.HookPoints(kratosconfig.HookPoints))
	pkgs, err := structure.GoList(context.Background(), root)
	if err != nil {
		return nil, err
	}
	packages, err := structure.PackagesDoc(pkgs)
	if err != nil {
		return nil, err
	}
	out["packages.md"] = []byte(docformat.Header + packages)
	out["structure-fingerprint.md"] = []byte(docformat.Header + structure.FingerprintDoc(pkgs))
	return out, nil
}
