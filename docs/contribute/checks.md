# 검사 실행

CI(`.github/workflows/ci.yml`)는 main 푸시와 PR마다 네 작업을 돌립니다. 각 단계의 명령은 저장소 루트에서 그대로 돌릴 수 있습니다. Go 버전은 `go.mod`의 `go` 줄과 같아야 합니다.

## 정적 검사와 단위 테스트

CI의 `static` 작업입니다. 위에서부터 차례로 돌립니다.

```bash
test -z "$(gofmt -l . | tee /dev/stderr)"
go vet ./... && go vet -tags integration ./...
go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run --build-tags integration ./...
go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./... && go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 -tags integration ./...
go test -count=1 ./...
go run ./cmd/envoyconfig deploy/envoy.json && test -z "$(git status --porcelain -- deploy/envoy.json | tee /dev/stderr)"
go run ./cmd/docgen docs/_generated && test -z "$(git status --porcelain -- docs/_generated | tee /dev/stderr)"
go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
```

- `go vet`과 golangci-lint는 `integration` 태그를 붙여 통합 테스트 코드도 봅니다.
- `go test ./...`는 통합 테스트를 빼고 돌립니다. 통합 테스트 파일에는 `//go:build integration`이 붙어 있습니다.
- 생성 파일 두 단계는 다시 만든 뒤 `git status`에 바뀐 파일이나 커밋하지 않은 새 파일이 보이면 그 이름을 출력하고 실패합니다. 실패하면 생성기를 돌린 결과를 커밋합니다.

## 통합 테스트

CI의 `integration` 작업입니다. Docker와 Docker Compose가 필요하고, 호스트에 여는 포트는 없습니다. compose 프로젝트 이름은 `auth-skel`입니다.

```bash
docker compose -p auth-skel -f integration/compose.yaml run --rm --no-deps envoy --mode validate -c /etc/envoy/envoy.json
docker compose -p auth-skel -f integration/compose.yaml run --rm test
docker compose -p auth-skel -f integration/compose.yaml down --volumes
docker compose -p auth-skel -f integration/compose.yaml --profile ory run --rm test-ory
docker compose -p auth-skel -f integration/compose.yaml --profile ory down --volumes
```

두 실행은 같은 Kratos·Hydra 포트를 쓰므로 사이에 `down`을 합니다.

### 돌아가는 방식

테스트 컨테이너(`golang` 이미지)는 `envoy` 컨테이너의 네트워크 네임스페이스에 붙어(`network_mode: service:envoy`) 저장소를 읽기 전용으로 마운트하고 `go test -tags integration`을 돌립니다. 테스트가 policy 서비스(`policy.Server`)를 같은 프로세스에서 띄우고, Envoy는 저장소의 `deploy/envoy.json`으로 돕니다.

| 실행 | 테스트 | Kratos·Hydra 자리 | 확인하는 것 |
| --- | --- | --- | --- |
| `test` | `TestEnvoyWithPolicy` | 테스트가 띄우는 기록용 HTTP 서버 | Envoy와 policy 서비스가 Kratos·Hydra에 무엇을 넘기는지, 상한과 응답 |
| `test-ory` | `TestEnvoyWithKratos`, `TestEnvoyWithHydra` | `ory` 프로필의 Kratos·Hydra 이미지(저장소는 메모리) | 실제 Kratos·Hydra와의 흐름 |

두 실행 모두 게스트 규칙을 켜고, Turnstile siteverify 자리에 기록용 서버를 띄웁니다. `test`는 시간 상한을 실제로 기다리므로 2분쯤 걸립니다.

## 이미지

CI의 `image` 작업입니다. 레지스트리에 올리지 않고 로컬 Docker에 넣습니다.

```bash
go run github.com/google/ko@v0.19.1 build --local --base-import-paths ./cmd/policy
```

## 문서

CI의 `docs` 작업입니다. Python 가상 환경은 저장소 밖에 둡니다. `VENV`에는 저장소 밖의 경로를 넣습니다.

```bash
VENV=../auth-docs-venv
python3 -m venv "$VENV"
"$VENV/bin/pip" install -r requirements-docs.txt
"$VENV/bin/mkdocs" build --strict
```

`--strict`는 경고 하나에도 실패합니다. 빌드 결과는 `site/`에 생기고 커밋하지 않습니다. 쓰면서 보려면 `serve`를 씁니다.

```bash
"$VENV/bin/mkdocs" serve -a 127.0.0.1:8000
```

### 문서에 값을 쓰는 방법

포트, 경로, 환경 변수, 상한, 요청 한도, 검사 순서, 거절 응답 같은 값은 `cmd/docgen`이 코드에서 만든 표(`docs/_generated/`)를 싣습니다. 페이지에는 값을 직접 적지 않고, include-markdown 플러그인의 `include-markdown` 지시문으로 표를 싣거나 표가 있는 페이지로 잇습니다. `docs/operate/configuration.md`가 그 예입니다. `docs/_generated/`는 `mkdocs.yml`의 `exclude_docs`로 따로 된 페이지가 되지 않습니다.

다이어그램은 mermaid로 그립니다.
