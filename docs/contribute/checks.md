# 검사 실행

CI(`.github/workflows/ci.yml`)는 main 푸시와 PR마다 네 작업을 돌립니다. 각 단계의 명령은 저장소 루트에서 그대로 돌릴 수 있습니다. Go 버전은 `go.mod`의 `go` 줄과 같아야 합니다.

## 정적 검사와 단위 테스트

CI의 `static` 작업입니다. 각 단계의 `run`을 위에서부터 차례로 돌립니다.

```yaml
{% include "../../.github/workflows/ci.yml" start="# docs:static:start" end="# docs:static:end" %}
```

- `golangci-lint config verify`는 `.golangci.yml`이 golangci-lint의 설정 스키마에 맞는지 봅니다.
- `go vet`과 golangci-lint는 `integration` 태그를 붙여 통합 테스트 코드도 봅니다.
- `go test ./...`는 통합 테스트를 빼고 돌립니다. 통합 테스트 파일에는 `//go:build integration`이 붙어 있습니다.
- 클라우드·플랫폼 이름 검사는 추적하는 파일(코드, 주석, 테스트, 템플릿, 워크플로, 문서)에서 특정 클라우드 사업자·플랫폼의 이름과 클라우드 메타데이터 주소를 찾아, 찾은 줄을 출력하고 실패합니다. 템플릿은 어느 플랫폼에도 묶이지 않게 쓰므로 그런 이름을 적지 않습니다. 찾지 않는 곳은 `TURNSTILE_VERIFY_URL`의 기본 주소(와 그 값을 실은 생성 표)뿐입니다. 커밋하기 전에 저장소 루트에서 같은 명령을 돌릴 수 있습니다.
- 생성 결과 비교 두 단계는 다시 만든 뒤 `git status`에 바뀐 파일이나 커밋하지 않은 새 파일이 보이면 그 이름을 출력하고 실패합니다([생성 파일](structure.md#생성-파일)).

### golangci-lint 설정

`.golangci.yml`은 기본 린터(`errcheck`, `govet`, `ineffassign`, `staticcheck`, `unused`)에 더해 켤 린터와 이 저장소의 규칙을 정합니다.

#### 허용한 import

`depguard`는 아래 목록 밖의 패키지를 import하면 실패합니다. `$gostd`는 표준 라이브러리이고, 나머지는 경로의 앞부분입니다.

```yaml
{% include "../../.golangci.yml" start="# docs:depguard:start" end="# docs:depguard:end" %}
```

새 모듈을 쓰려면 `go get`으로 `go.mod`에 더하고, 그 모듈에서 import하는 경로의 앞부분을 `allow`에 더합니다. 의존성 갱신 방식은 [의존성 갱신](dependencies.md)에 있습니다.

#### 환경 변수 읽기

`forbidigo`는 `os.Getenv`, `os.LookupEnv`, `os.Environ`을 부르면 실패합니다. policy 서비스가 읽는 환경 변수는 `internal/policy/env.go`의 `EnvVars` 한 곳에 모이고 문서의 환경 변수 표가 그 목록에서 만들어지므로, 환경 변수는 `EnvVar`의 `Value`나 `Bool`로 읽습니다.

```yaml
{% include "../../.golangci.yml" start="# docs:forbidigo:start" end="# docs:forbidigo:end" %}
```

`env.go`만 이 규칙에서 빠집니다.

```yaml
{% include "../../.golangci.yml" start="# docs:forbidigo-exclusion:start" end="# docs:forbidigo-exclusion:end" %}
```

#### 크기와 반복

`funlen`(함수 길이), `gocognit`(인지 복잡도), `nestif`(if 중첩), `dupl`(겹친 코드), `goconst`(되풀이한 문자열), `lll`(줄 길이)은 기본 한도로 봅니다. 한도를 넘으면 함수를 주제별로 나누고, 여러 곳에서 쓰는 필드·헤더 이름은 그 주제의 파일에 이름 붙인 상수로 둡니다. HTTP 메서드는 `net/http`의 상수(`http.MethodGet` 등)를 씁니다.

테스트 함수도 같은 한도로 봅니다. `Test` 함수 하나에는 한 주제의 하위 테스트를 두고, 여러 함수가 함께 쓰는 준비는 도우미 함수로 둡니다. 한 테스트 파일에 주제가 여럿이면 주제별 파일로 나눕니다.

#### 예외

아래 경우는 해당 린터가 보지 않습니다.

```yaml
{% include "../../.golangci.yml" start="# docs:exclusions:start" end="# docs:exclusions:end" %}
```

## 통합 테스트

CI의 `integration` 작업입니다. Docker와 Docker Compose가 필요하고, 호스트에 여는 포트는 없습니다. compose 프로젝트 이름은 `auth-skel`입니다.

```yaml
{% include "../../.github/workflows/ci.yml" start="# docs:integration:start" end="# docs:integration:end" %}
```

두 실행은 같은 Kratos·Hydra 포트를 쓰므로 사이에 `down`을 합니다.

### 실행 방식

`integration/compose.yaml`은 배포 템플릿 `deploy/compose.yaml`을 `include`하고, 테스트 값(`integration/test.env`: 메모리 저장소, 테스트용 비밀 값)과 덧씌울 것(`integration/compose.override.yaml`)을 얹습니다. 덧씌우는 것은 다음 셋입니다.

- Envoy의 호스트 포트를 열지 않습니다.
- Kratos가 보내는 메일을 받는 SMTP 수신 서버(mailpit)를 같은 네임스페이스에 띄웁니다.
- Hydra를 `--dev`로 띄워 `http` issuer를 받게 합니다.

테스트 컨테이너(`golang` 이미지)는 `envoy` 컨테이너의 네트워크 네임스페이스에 붙어 저장소를 읽기 전용으로 마운트하고 `go test -tags integration`을 돌립니다. 테스트가 policy 서비스(`policy.Server`)를 같은 프로세스에서 띄우므로 템플릿의 `policy` 컨테이너는 띄우지 않습니다.

| 실행 | 테스트 | Kratos·Hydra 자리 | 확인하는 것 |
| --- | --- | --- | --- |
| `test` | `TestEnvoyWithPolicy`로 시작하는 테스트 | 테스트가 띄우는 기록용 HTTP 서버 | Envoy와 policy 서비스가 Kratos·Hydra에 무엇을 넘기는지, 상한과 응답 |
| `test-ory` | `TestEnvoyWithKratos`로 시작하는 테스트, `TestEnvoyWithHydra` | 템플릿의 Kratos·Hydra | 실제 Kratos·Hydra와의 흐름, Kratos가 SMTP로 보낸 복구 메일 |

두 실행 모두 게스트 규칙을 켜고, Turnstile siteverify 자리에 기록용 서버를 띄우며, 클라이언트 주소 헤더를 `X-Client-Ip`로 정합니다. 테스트마다 기록용 서버와 policy 서비스를 새로 띄우고 끝나면 닫습니다. `test`는 시간 상한을 실제로 기다리므로 2분 30초쯤 걸립니다.

!!! tip "하위 테스트 하나만 실행"
    `run`에 명령을 덧붙이면 compose 파일의 명령 대신 돕니다. `-run`에 테스트 이름과 하위 테스트 이름의 일부를 넣습니다.

    ```bash
    docker compose -p auth-skel -f integration/compose.yaml run --rm test go test -tags integration -count=1 -v -run '^TestEnvoyWithPolicyEnvoyTimeouts$/27초' ./integration/
    ```

## 이미지

CI의 `image` 작업입니다. 레지스트리에 올리지 않고 로컬 Docker에 넣습니다.

```yaml
{% include "../../.github/workflows/ci.yml" start="# docs:image:start" end="# docs:image:end" %}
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

### 문서의 값 표기

포트, 경로, 환경 변수, 상한, 요청 한도, 검사 순서, 거절 응답 같은 값은 `cmd/docgen`이 코드에서 만든 표(`docs/_generated/`)를 싣습니다. 페이지에는 값을 직접 적지 않고, include-markdown 플러그인의 `include-markdown` 지시문으로 표를 싣거나 표가 있는 페이지로 잇습니다. `docs/_generated/`는 `mkdocs.yml`의 `exclude_docs`로 따로 된 페이지가 되지 않습니다.

저장소의 다른 파일(compose 파일, Kratos·Hydra 설정, `env.example`, CI 단계)에 있는 내용은 `include` 지시문으로 그 파일에서 싣습니다. 파일의 일부만 실을 때는 그 파일에 `# docs:<이름>:start`와 `# docs:<이름>:end` 주석을 두고 `start`·`end`로 가리킵니다. 표시 주석이 없어지면 `mkdocs build --strict`가 실패합니다. `docs/operate/running.md`가 그 예입니다.

다이어그램은 mermaid로 그립니다.
