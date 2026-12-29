# 검사 실행

CI(`.github/workflows/ci.yml`)는 main 브랜치에 푸시할 때와 PR마다 정적 검사와 단위 테스트, 통합 테스트, Kubernetes 매니페스트 검사, 문서 빌드를 실행합니다. 각 단계의 명령은 저장소 루트에서 그대로 실행할 수 있습니다. 로컬의 Go 버전은 `go.mod`의 `go` 지시문과 일치해야 합니다.

## 정적 검사와 단위 테스트

CI의 `static` 작업입니다. 각 단계의 `run` 명령을 위에서부터 순서대로 실행합니다.

```yaml
{% include "../../.github/workflows/ci.yml" start="# docs:static:start" end="# docs:static:end" %}
```

- `go test ./...`는 통합 테스트를 제외하고 실행됩니다. 통합 테스트 파일에는 `//go:build integration`이 지정되어 있습니다.
- 단위 테스트와 통합 테스트는 테스트 순서를 섞어 실행합니다(`-shuffle=on`). 실패하면 출력의 `-test.shuffle <값>`을 `-shuffle=<값>`으로 지정해 같은 순서로 다시 실행할 수 있습니다.
- 플랫폼 이름 검사는 저장소의 모든 파일에서 특정 클라우드 사업자나 플랫폼의 이름, 클라우드 메타데이터 주소를 검색합니다. 발견되면 해당 줄을 출력하고 실패합니다. `TURNSTILE_VERIFY_URL`의 기본 주소만 예외입니다.
- 생성 결과 비교 단계는 파일을 다시 생성한 뒤, 변경된 파일이나 커밋되지 않은 새 파일이 있으면 파일 이름을 출력하고 실패합니다([변경에 따르는 작업](rules.md#변경-후속-작업)).

### 테스트 파일 배치

테스트는 검사하는 소스 파일 옆에 두고, 파일 이름을 소스 파일과 짝지어 짓습니다. 예를 들어 `internal/adapter/ratelimit/store.go`의 테스트는 다음과 같습니다.

| 테스트의 종류 | 파일 | 패키지 |
| --- | --- | --- |
| 공개 API만 사용하는 테스트 | `store_test.go` | 외부 테스트 패키지(`package ratelimit_test`) |
| 비공개 이름을 사용하는 테스트 | `store_internal_test.go` | 같은 패키지(`package ratelimit`) |
| 주제별로 나눈 테스트 | `store_<주제>_test.go`, `store_internal_<주제>_test.go` | 위와 같음 |

여러 테스트가 함께 쓰는 도우미는 가장 관련 있는 테스트 파일에 둡니다. 소스 파일과 짝이 맞지 않는 테스트 파일은 두지 않습니다.

동작별로 묶은 테스트는 소스 파일과 짝짓지 않고 별도 디렉터리에 둡니다. 도우미만 있는 파일은 `*_helpers_test.go`로 이름 짓습니다.

- `internal/extproc/extproctest`: Envoy가 보내는 ext_proc 메시지로 검사 규칙을 확인하는 테스트. 파일은 요청 제한, 게스트, 설정처럼 동작별로 나눕니다.
- `integration/`: 실제 Envoy, Kratos, Hydra로 확인하는 통합 테스트.

저장소의 `.vscode/settings.json`은 VS Code 탐색기에서 `x_test.go`, `x_internal_test.go`, `x_<주제>_test.go`를 `x.go` 아래로 접어 보여 줍니다.

### 소스 구조

아래 규칙은 린터와 `go test`가 확인합니다. 테스트 파일에도 같은 상한이 적용되며, 경로별 예외는 없습니다.

| 규칙 | 확인하는 곳 | 맞추는 방법 |
| --- | --- | --- |
| 파일 하나는 코드 200줄까지(주석과 빈 줄 제외) | golangci-lint의 `revive`(`file-length-limit`) | 하는 일이나 주제별로 파일을 나눕니다 |
| 메서드가 없는 구조체 타입은 그 패키지의 `dto.go`에 선언 | `tools/structcheck`(`go test`) | 타입을 `dto.go`로 옮깁니다 |
| `dto.go`는 입출력 패키지(`net`, `os`, `io`, `log`, `context` 등)와 외부 호출 패키지를 import하지 않음 | golangci-lint의 `depguard` | 입출력이 필요한 코드는 다른 파일에 둡니다 |
| `internal/`, 묶음 디렉터리, 안쪽 `internal/`은 바로 아래 디렉터리를 8개까지 | `tools/structcheck`(`go test`) | 하위 패키지를 묶거나 줄입니다 |
| 패키지 하나의 코드는 기준 줄 수까지(테스트 파일과 생성된 파일 제외) | `tools/structcheck`(`go test`) | 패키지를 나눕니다. 한 패키지만 사용하는 패키지는 그 패키지의 `internal/` 아래에 둡니다 |
| `//nolint`에는 린터 이름과 까닭을 적음 | golangci-lint의 `nolintlint` | `//nolint:<린터> // 까닭` |

패키지 크기의 기준은 고정된 값이 아니라 검사할 때마다 저장소의 모든 패키지에서 계산합니다. 줄 수는 파일 길이 규칙과 같은 방식으로 셉니다.

```
기준 = 중앙값 + 3 × (1.4826 × MAD)
```

MAD는 각 패키지의 줄 수가 중앙값에서 떨어진 거리의 중앙값입니다. 실패 메시지에 그때의 중앙값과 기준이 함께 출력됩니다.

```
internal/policy/: 코드가 750줄로 기준 465.5줄을 넘는다(패키지 26개의 중앙값 107.5줄 + 3 × 흩어짐 119.3줄). ...
```

패키지를 추가하거나 나누면 기준도 달라지므로, 변경하지 않은 패키지가 새로 실패할 수 있습니다. 그때도 메시지의 패키지를 나눕니다.

### 저장소 구조 문서의 확인 표시

[저장소 구조](structure.md)의 패키지 목록과 사용 표는 생성되지만, 그림과 묶음별 설명, `README.md`의 프로젝트 구조 표는 손으로 고칩니다. 구조가 바뀌었을 때 이 부분을 빠뜨리지 않도록 `docs/contribute/structure.md` 맨 위에 확인 표시가 있습니다.

```
<!-- structure-reviewed: 69034a709eaa -->
```

값은 패키지 경로의 집합과 묶음 사이의 import 관계에서 계산한 지문입니다. 패키지를 추가, 삭제, 이동하거나 다른 묶음의 패키지를 새로 import하면 지문이 달라져 `go test`의 `TestStructureReviewed`가 실패합니다.

1. 실패 메시지의 "바뀐 것"을 확인합니다. `docs/_generated/structure-fingerprint.md`의 diff에서도 볼 수 있습니다.
2. 구조 문서의 그림과 묶음별 설명, `README.md`의 프로젝트 구조 표를 고칩니다.
3. 확인 표시의 값을 실패 메시지에 나온 값으로 바꿉니다.

파일 내용이나 줄 수만 바뀐 변경에는 지문이 달라지지 않습니다.

한 패키지만 사용하는 패키지는 그 패키지의 `internal/` 아래에 둡니다(`internal/policy/internal/submission`, `internal/consent/internal/hydra`). 안쪽 `internal/`의 패키지는 그 바깥 패키지와 하위에서만 import할 수 있으며, 컴파일러가 확인합니다.

### 테스트 assertion

테스트의 assertion은 testify의 `require`(실패하면 그 테스트를 멈춤)와 `assert`(실패해도 이어서 확인)로 작성합니다. `require`는 테스트 고루틴에서만 호출할 수 있으므로 별도 고루틴과 테스트용 HTTP 서버의 핸들러에서는 `assert`를 사용합니다. `testifylint`가 사용법을 검사합니다.

### golangci-lint 설정

`.golangci.yml`을 고쳤다면 설정 파일이 golangci-lint의 스키마에 맞는지 확인합니다.

```bash
go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 config verify
```

CI는 이 명령을 실행하지 않습니다.

#### 허용된 import

`depguard`는 아래 목록에 없는 패키지를 import하면 오류를 냅니다. `$gostd`는 표준 라이브러리를 뜻하며, 나머지는 import 경로의 접두사입니다.

```yaml
{% include "../../.golangci.yml" start="# docs:depguard:start" end="# docs:depguard:end" %}
```

`test-only` 규칙에 따라 testify는 테스트 파일에서만 import할 수 있습니다. 새 모듈을 사용하려면 `go get`으로 `go.mod`에 추가한 뒤, 해당 모듈의 import 경로 접두사를 `allow` 목록에 추가하세요.

#### 환경 변수 읽기

`forbidigo`는 `os.Getenv`, `os.LookupEnv`, `os.Environ` 호출을 금지합니다. policy 서비스가 읽는 환경 변수는 `internal/config/envvar/envvar.go`에 모두 정의되어 있고, 문서의 환경 변수 표도 이 목록에서 생성됩니다. 환경 변수는 `envvar.Var`의 `Value` 또는 `Bool` 메서드로 읽어야 합니다.

```yaml
{% include "../../.golangci.yml" start="# docs:forbidigo:start" end="# docs:forbidigo:end" %}
```

`envvar.go`만 이 규칙에서 제외됩니다.

```yaml
{% include "../../.golangci.yml" start="# docs:forbidigo-exclusion:start" end="# docs:forbidigo-exclusion:end" %}
```

#### 크기와 중복

`funlen`(함수 길이), `gocognit`(인지 복잡도), `nestif`(if 중첩), `dupl`(중복 코드), `goconst`(반복되는 문자열), `lll`(줄 길이)은 기본 기준을 적용합니다. 테스트 함수에도 같은 기준이 적용됩니다. 기준을 초과하면 함수를 주제별로 분리하세요.

#### 예외

다음 경우에는 해당 린터를 적용하지 않습니다.

```yaml
{% include "../../.golangci.yml" start="# docs:exclusions:start" end="# docs:exclusions:end" %}
```

#### 지원 중단 패키지의 호출

`internal/clientid/tempclaudecoderedirect`와 `internal/clientid/tempchatgptappauth`는 지원 중단(`Deprecated`)으로 표시한 패키지입니다. 새로 호출하는 코드가 드러나도록 `golangci-lint run`은 두 패키지를 import하는 곳을 모두 `staticcheck`의 SA1019로 지적하고 실패합니다. 지적을 `//nolint`나 `.golangci.yml`의 예외로 끄지 않습니다.

CI는 golangci-lint의 지적 중 `.github/golangci-lint-allowed.json`에 적힌 것만 통과시키고, 나머지가 하나라도 있으면 그 지적을 출력하고 실패합니다. 로컬에서 같은 결과를 확인하려면 위 `golangci-lint` 단계의 명령을 실행합니다. `jq`가 필요합니다.

| 목록의 필드 | 내용 |
| --- | --- |
| `linter` | 지적한 린터의 이름 |
| `text` | 지적 문구에 들어 있어야 하는 글자. 지원 중단 패키지의 import 경로를 적습니다 |
| `reason` | 통과시키는 까닭 한 줄 |

## 통합 테스트

CI의 `envoy-config`, `integration`, `integration-features`, `integration-ory`, `integration-features-ory`, `integration-postquantum` 작업입니다. Docker와 Docker Compose가 필요하며, 호스트의 포트는 사용하지 않습니다.

CI는 여섯 작업을 각각 다른 러너에서 동시에 실행합니다. 로컬에서는 아래 순서대로 실행합니다.

```yaml
{% include "../../.github/workflows/ci.yml" start="# docs:integration-envoy:start" end="# docs:integration-envoy:end" %}
{% include "../../.github/workflows/ci.yml" start="# docs:integration-test:start" end="# docs:integration-test:end" %}
{% include "../../.github/workflows/ci.yml" start="# docs:integration-test-features:start" end="# docs:integration-test-features:end" %}
{% include "../../.github/workflows/ci.yml" start="# docs:integration-test-ory:start" end="# docs:integration-test-ory:end" %}
{% include "../../.github/workflows/ci.yml" start="# docs:integration-test-features-ory:start" end="# docs:integration-test-features-ory:end" %}
{% include "../../.github/workflows/ci.yml" start="# docs:integration-test-postquantum:start" end="# docs:integration-test-postquantum:end" %}
```

각 테스트는 같은 포트를 사용하므로 사이에 반드시 `down`을 실행해야 합니다.

### 실행 방식

`integration/compose.yaml`은 `deploy/compose.yaml`을 `include`한 뒤 테스트용 값(`integration/test.env`)과 변경 사항(`integration/compose.override.yaml`)을 적용합니다. 선택 기능을 모두 활성화한 테스트는 여기에 `integration/compose.features.yaml`과 `integration/features.env`를 추가로 적용합니다. 양자내성 키 교환 테스트는 `integration/compose.postquantum.yaml`과 `integration/postquantum.env`를 적용하고, 실행할 때마다 새로 만든 인증서로 TLS 1.3과 X25519MLKEM768만 받는 PostgreSQL과 https 서버를 띄웁니다.

| 서비스 | Kratos, Hydra | 검증 내용 |
| --- | --- | --- |
| `envoy-variants` | 없음 | 환경 변수 조합별 Envoy 설정을 생성합니다. 이어지는 단계에서 `envoy --mode validate`로 검사합니다 |
| `test` | 요청을 기록하는 테스트용 HTTP 서버 | Envoy와 policy 서비스가 Kratos, Hydra로 전달하는 요청, 제한과 응답 |
| `test-features` | 요청을 기록하는 테스트용 HTTP 서버 | 출처 확인, CORS, 관리 API 접근, `hook-client`의 클라이언트 등록과 토큰 요청 |
| `test-ory` | `deploy/`의 실제 Kratos, Hydra | 회원 가입부터 로그인까지의 흐름, 게스트, 메일 발송 |
| `test-features-ory` | `deploy/`의 실제 Kratos, Hydra | 관리 API 접근, 애플리케이션 훅 |
| `test-features-ory-hook-token` | `deploy/`의 실제 Kratos, Hydra | 액세스 토큰 유효 시간을 짧게 바꾼 뒤 훅 클라이언트 등록 시점과 훅 요청 토큰의 재사용, 갱신 |
| `test-postquantum` | `deploy/`의 실제 Kratos, Hydra(저장소는 X25519MLKEM768만 받는 PostgreSQL) | Kratos와 Hydra → PostgreSQL, Envoy 훅 리스너 → https 훅 주소, policy 서비스의 HTTP 클라이언트 → https 서버가 X25519MLKEM768만 받는 서버에 연결되는지. 먼저 X25519만 제안하는 연결이 거절되는지 확인하고, 실패하면 연결하지 못한 구간을 출력합니다. PostgreSQL이 Kratos나 Hydra의 연결을 받지 않는 동안 `/health/ready`는 503, `/health/alive`는 200인지, `RATE_LIMIT_ENABLED`가 `false`여도 `/health/ready`의 요청 제한이 적용되는지도 확인합니다 |

`test`는 시간 제한이 실제로 만료될 때까지 기다리는 테스트가 포함되어 있어 3분 정도 걸립니다.

!!! tip "개별 테스트 실행"
    `run` 뒤에 명령을 지정하면 Compose 파일에 정의된 명령 대신 실행됩니다. `-run`에 테스트 이름과 하위 테스트 이름의 일부를 지정하세요.

    ```bash
    docker compose -p auth-skel -f integration/compose.yaml run --rm test go test -tags integration -count=1 -v -run '^TestEnvoyWithPolicyEnvoyTimeouts$/27초' ./integration/
    ```

## 취약점 검사

`.github/workflows/vulncheck.yml`이 매주 월요일 09:00(한국 시간)에 Go 모듈과 표준 라이브러리의 알려진 취약점을 검사합니다.

```yaml
{% include "../../.github/workflows/vulncheck.yml" start="# docs:vulncheck:start" end="# docs:vulncheck:end" %}
```

Go 모듈이나 Go 버전을 바꿨다면 PR을 올리기 전에 같은 명령을 실행합니다.

## 이미지 취약점 검사

`.github/workflows/trivy.yml`이 policy 이미지와 `deploy/compose.yaml`의 외부 이미지에 알려진 취약점이 있는지 [Trivy](https://trivy.dev/)로 검사합니다.

`scan` 작업이 매일 09:00(한국 시간)에 실행되고 수동으로도 실행할 수 있습니다. 결과는 이미지별 code scanning 알림에 표시됩니다.

취약점이 있어도 작업은 실패하지 않습니다. 이미지나 취약점 DB를 받지 못하거나 검사를 끝내지 못하면 실패합니다.

알림의 수정 버전은 이미지 안 패키지의 수정 버전입니다. 그 패키지를 올린 외부 이미지가 나왔는지는 해당 프로젝트의 릴리스에서 확인합니다. 수정 버전이 없는 취약점도 알림에 포함됩니다.

policy 이미지는 `linux/amd64`로 빌드한 것만 검사합니다.

로컬에서는 [policy 이미지](../reference/containers.md#policy-이미지)를 빌드한 뒤 다음 명령으로 확인합니다. 외부 이미지는 이미지 주소를 바꿔 실행합니다.

```bash
trivy image --scanners vuln --severity HIGH,CRITICAL --ignore-unfixed ko.local/policy:latest
```

## 코드 분석

`.github/workflows/codeql.yml`이 Go 코드를 [CodeQL](https://codeql.github.com/)의 기본 쿼리로 분석합니다. PR마다, main과 dev 브랜치에 푸시할 때, 매주 월요일 09:00(한국 시간)에 실행합니다.

결과는 code scanning 알림에 표시됩니다. 빌드나 분석을 끝내지 못하면 `go` 작업이 실패합니다. PR에서 새로 생긴 알림은 PR의 `Code scanning results / CodeQL` 검사에 표시됩니다. 이 검사는 기본 설정에서 심각도가 `error`이거나 보안 심각도가 `high` 이상인 새 알림이 있으면 실패합니다.

## Kubernetes 매니페스트

CI의 `kubernetes` 작업입니다. `kubectl`이 필요하며 클러스터는 사용하지 않습니다. `deploy/`를 복사해 예시 설정 파일로 렌더링한 결과를 Kubernetes 스키마로 검사하고, 모든 객체에 공통 레이블이 있는지 확인합니다. 기본 구성과 선택 구성을 넣은 구성을 각각 검사합니다.

스키마는 `-kubernetes-version`에 지정한 버전으로 내려받아 `~/.cache/kubeconform`에 저장하고, 다음 실행부터는 저장한 파일을 사용합니다.

```yaml
{% include "../../.github/workflows/ci.yml" start="# docs:kubernetes:start" end="# docs:kubernetes:end" %}
```

컨테이너가 받는 환경 변수와 이미지가 `deploy/compose.yaml`과 같은지는 `go test`(`cmd/policy`)가 확인합니다.

## 이미지

PR의 CI는 policy 이미지를 빌드하지 않습니다. 빌드 방법을 바꿨다면 [policy 이미지](../reference/containers.md#policy-이미지)의 명령으로 빌드해 확인합니다.

## 문서

CI의 `docs` 작업입니다. Python 가상 환경은 저장소 외부에 생성합니다.

```bash
VENV=../auth-docs-venv
python3 -m venv "$VENV"
"$VENV/bin/pip" install -r requirements-docs.txt
"$VENV/bin/mkdocs" build --strict
```

`--strict` 옵션을 사용하면 경고가 하나라도 있을 때 빌드가 실패합니다. 작성 중인 문서를 미리 보려면 `serve`를 사용하세요.

```bash
"$VENV/bin/mkdocs" serve -a 127.0.0.1:8000
```

미리 보기 주소는 `http://127.0.0.1:8000/auth/`입니다.

main 브랜치에 푸시하면 `.github/workflows/docs.yml`이 같은 명령으로 빌드한 결과를 <https://onprem-hipster-timer.github.io/auth/>에 배포합니다.

### 다른 파일의 포함 내용

문서 페이지에는 저장소의 다른 파일에서 가져온 내용이 포함되어 있습니다. 표는 `cmd/docgen`이 생성한 `docs/_generated/`에서, 설정과 명령은 원본 파일의 `docs:<이름>:start`와 `docs:<이름>:end` 주석 사이에서 가져옵니다. 이 주석을 삭제하거나 이름을 변경하면 `mkdocs build --strict`가 실패하므로, 해당 내용을 가져오는 문서 페이지도 함께 수정해야 합니다.

### Material for MkDocs 지원 종료 경고

`mkdocs build`와 `mkdocs serve`는 Material for MkDocs의 지원이 2027년 5월 5일에 끝나니 후속 도구인 [Zensical](https://zensical.org/)을 써 보라는 경고를 출력합니다. 이 경고는 `--strict` 빌드를 실패시키지 않습니다.

문서는 아직 Material for MkDocs로 빌드합니다. Zensical은 검색할 때 열리는 창의 문구(입력란 안내, 결과 수)를 아직 영어로만 보여 주어([사이트 검색](https://zensical.org/docs/setup/search/)) 한국어 문서에 영어 검색 창이 나옵니다. Zensical이 이 창을 한국어로 보여 주면 Zensical로 옮깁니다.

옮길 때는 `start`와 `end`로 원본 파일의 일부를 가져오는 포함 구문을 [Snippets의 구간 표기](https://facelessuser.github.io/pymdown-extensions/extensions/snippets/#snippet-sections)로 바꿉니다. Zensical은 include-markdown의 `start`와 `end`를 무시하고 파일 전체를 가져오며, `--strict` 빌드도 이를 알리지 않습니다([MkDocs 플러그인 호환 표](https://zensical.org/docs/compatibility/mkdocs/plugins/)).
