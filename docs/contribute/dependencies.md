# 의존성 올리기

Go 모듈, 통합 테스트 이미지, GitHub Actions는 Dependabot이 올리고, 나머지는 손으로 올립니다. 어느 쪽이든 PR의 CI가 [검사 실행](checks.md)의 검사를 모두 돌립니다.

## Dependabot

`.github/dependabot.yml`은 매주 월요일 09:00(Asia/Seoul)에 세 가지 PR을 엽니다. 새 버전은 정해진 기간이 지난 뒤에 올립니다.

| 대상 | 범위 | 묶음 |
| --- | --- | --- |
| Go 모듈 | `go.mod`의 모듈. `go` 줄(Go 버전)은 올리지 않습니다 | minor·patch를 한 PR로 |
| Docker Compose | `integration/compose.yaml`의 이미지(Envoy, Kratos, Hydra, golang). 태그와 digest를 함께 올립니다 | 한 PR로 |
| GitHub Actions | 워크플로의 action | 한 PR로 |

## PR에서 확인하는 것

- Go 모듈: `static` 작업(빌드, 정적 검사, govulncheck, 단위 테스트, 생성 파일 비교)과 통합 테스트. `github.com/envoyproxy/go-control-plane/envoy`가 오르면 생성한 Envoy 설정이 달라질 수 있습니다. 비교 단계가 실패하면 `go run ./cmd/envoyconfig deploy/envoy.json`로 다시 만들어 커밋합니다.
- Compose 이미지: `integration` 작업이 새 이미지로 Envoy 설정을 읽고 통합 테스트 두 벌을 돌립니다. Envoy, Kratos, Hydra를 올릴 때 볼 것은 [버전 올리기](../operate/upgrades.md)에 있습니다.
- GitHub Actions: `actionlint`와 모든 작업.

## 손으로 올리는 것

### Go 버전

`go.mod`의 `go` 줄과 `integration/compose.yaml`의 `golang` 이미지 태그를 같은 버전으로 함께 바꿉니다. CI는 `go.mod`의 버전으로 Go를 설치합니다.

### CI가 `go run`으로 부르는 도구

golangci-lint, govulncheck, actionlint, ko는 `.github/workflows/ci.yml`의 `go run ...@<버전>`에 버전이 있습니다. 올리려면 그 버전을 바꾸고, 문서의 명령([검사 실행](checks.md), [이미지와 Envoy 설정](../operate/build.md))도 같이 바꿉니다.

### 문서 빌드 도구

`requirements-docs.in`에 도구를 적고, 고정 버전은 pip-tools가 `requirements-docs.txt`에 씁니다. 가상 환경은 [문서](checks.md#문서) 빌드와 같은 것을 씁니다.

```bash
"$VENV/bin/pip" install pip-tools
"$VENV/bin/pip-compile" --upgrade requirements-docs.in
"$VENV/bin/mkdocs" build --strict
```
