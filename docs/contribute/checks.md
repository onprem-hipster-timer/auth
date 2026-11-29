# 검사 실행

CI(`.github/workflows/ci.yml`)는 main 브랜치에 푸시할 때와 PR마다 네 가지 작업을 실행합니다. 각 단계의 명령은 저장소 루트에서 그대로 실행할 수 있습니다. 로컬의 Go 버전은 `go.mod`의 `go` 지시문과 일치해야 합니다.

## 정적 검사와 단위 테스트

CI의 `static` 작업입니다. 각 단계의 `run` 명령을 위에서부터 순서대로 실행합니다.

```yaml
{% include "../../.github/workflows/ci.yml" start="# docs:static:start" end="# docs:static:end" %}
```

- `golangci-lint config verify`는 `.golangci.yml`의 형식이 올바른지 검사합니다.
- `go vet`과 golangci-lint는 `integration` 태그를 지정해 통합 테스트 코드까지 검사합니다.
- `go test ./...`는 통합 테스트를 제외하고 실행됩니다. 통합 테스트 파일에는 `//go:build integration`이 지정되어 있습니다.
- 플랫폼 이름 검사는 저장소의 모든 파일에서 특정 클라우드 사업자나 플랫폼의 이름, 클라우드 메타데이터 주소를 검색합니다. 발견되면 해당 줄을 출력하고 실패합니다. `TURNSTILE_VERIFY_URL`의 기본 주소만 예외입니다.
- 생성 결과 비교 단계는 파일을 다시 생성한 뒤, 변경된 파일이나 커밋되지 않은 새 파일이 있으면 파일 이름을 출력하고 실패합니다([변경에 따르는 작업](rules.md#변경에-따르는-작업)).

### golangci-lint 설정

`.golangci.yml`에는 기본 린터(`errcheck`, `govet`, `ineffassign`, `staticcheck`, `unused`) 외에 추가로 사용하는 린터와 저장소 고유의 규칙이 정의되어 있습니다.

#### 허용된 import

`depguard`는 아래 목록에 없는 패키지를 import하면 오류를 냅니다. `$gostd`는 표준 라이브러리를 뜻하며, 나머지는 import 경로의 접두사입니다.

```yaml
{% include "../../.golangci.yml" start="# docs:depguard:start" end="# docs:depguard:end" %}
```

새 모듈을 사용하려면 `go get`으로 `go.mod`에 추가한 뒤, 해당 모듈의 import 경로 접두사를 `allow` 목록에 추가하세요. 의존성 갱신에 대해서는 [의존성 갱신](dependencies.md)을 참고하세요.

#### 환경 변수 읽기

`forbidigo`는 `os.Getenv`, `os.LookupEnv`, `os.Environ` 호출을 금지합니다. policy 서비스가 읽는 환경 변수는 `internal/policy/env.go`의 `EnvVars`에 모두 정의되어 있고, 문서의 환경 변수 표도 이 목록에서 생성됩니다. 환경 변수는 `EnvVar`의 `Value` 또는 `Bool` 메서드로 읽어야 합니다.

```yaml
{% include "../../.golangci.yml" start="# docs:forbidigo:start" end="# docs:forbidigo:end" %}
```

`env.go`만 이 규칙에서 제외됩니다.

```yaml
{% include "../../.golangci.yml" start="# docs:forbidigo-exclusion:start" end="# docs:forbidigo-exclusion:end" %}
```

#### 크기와 중복

`funlen`(함수 길이), `gocognit`(인지 복잡도), `nestif`(if 중첩), `dupl`(중복 코드), `goconst`(반복되는 문자열), `lll`(줄 길이)은 기본 기준을 적용합니다. 테스트 함수에도 같은 기준이 적용됩니다. 기준을 초과하면 함수를 주제별로 분리하고, 테스트 파일 하나에 여러 주제가 섞여 있다면 파일도 주제별로 분리하세요.

#### 예외

다음 경우에는 해당 린터를 적용하지 않습니다.

```yaml
{% include "../../.golangci.yml" start="# docs:exclusions:start" end="# docs:exclusions:end" %}
```

## 통합 테스트

CI의 `integration` 작업입니다. Docker와 Docker Compose가 필요하며, 호스트의 포트는 사용하지 않습니다. Compose 프로젝트 이름은 `auth-skel`입니다.

```yaml
{% include "../../.github/workflows/ci.yml" start="# docs:integration:start" end="# docs:integration:end" %}
```

두 테스트는 같은 포트를 사용하므로 사이에 반드시 `down`을 실행해야 합니다.

### 실행 방식

`integration/compose.yaml`은 `deploy/compose.yaml`을 `include`한 뒤 테스트용 값(`integration/test.env`)과 변경 사항(`integration/compose.override.yaml`)을 적용합니다. 변경 사항은 다음 세 가지입니다.

- Envoy의 포트를 호스트에 열지 않습니다.
- Kratos가 발송하는 메일을 수신할 SMTP 서버(mailpit)를 같은 네임스페이스에 실행합니다.
- Hydra를 `--dev` 옵션으로 실행해 `http` issuer를 허용합니다.

테스트 컨테이너(`golang` 이미지)는 `envoy` 컨테이너의 네트워크 네임스페이스를 공유하며, 저장소를 읽기 전용으로 마운트해 `go test -tags integration`을 실행합니다. policy 서비스(`policy.Server`)는 테스트 프로세스 안에서 실행되므로 `deploy/compose.yaml`의 `policy` 컨테이너는 실행하지 않습니다.

| 서비스 | 실행하는 테스트 | Kratos, Hydra | 검증 내용 |
| --- | --- | --- | --- |
| `test` | `TestEnvoyWithPolicy`로 시작하는 테스트 | 요청을 기록하는 테스트용 HTTP 서버 | Envoy와 policy 서비스가 Kratos, Hydra로 전달하는 요청, 제한과 응답 |
| `test-ory` | `TestEnvoyWithKratos`로 시작하는 테스트, `TestEnvoyWithHydra` | `deploy/`의 실제 Kratos, Hydra | 실제 Kratos, Hydra와의 연동, Kratos가 SMTP로 발송한 복구 메일 |

두 테스트 모두 게스트 기능을 활성화하고, Turnstile siteverify 대신 테스트용 서버를 사용하며, 클라이언트 주소 헤더를 `X-Client-Ip`로 설정합니다. `test`는 시간 제한이 실제로 만료될 때까지 기다리는 테스트가 포함되어 있어 2분 30초 정도 걸립니다.

!!! tip "개별 테스트 실행"
    `run` 뒤에 명령을 지정하면 Compose 파일에 정의된 명령 대신 실행됩니다. `-run`에 테스트 이름과 하위 테스트 이름의 일부를 지정하세요.

    ```bash
    docker compose -p auth-skel -f integration/compose.yaml run --rm test go test -tags integration -count=1 -v -run '^TestEnvoyWithPolicyEnvoyTimeouts$/27초' ./integration/
    ```

## 이미지

CI의 `image` 작업입니다. 레지스트리에 푸시하지 않고 로컬 Docker에만 등록합니다.

```yaml
{% include "../../.github/workflows/ci.yml" start="# docs:image:start" end="# docs:image:end" %}
```

## 문서

CI의 `docs` 작업입니다. Python 가상 환경은 저장소 외부에 생성합니다.

```bash
VENV=../auth-docs-venv
python3 -m venv "$VENV"
"$VENV/bin/pip" install -r requirements-docs.txt
"$VENV/bin/mkdocs" build --strict
```

`--strict` 옵션을 사용하면 경고가 하나라도 있을 때 빌드가 실패합니다. 빌드 결과는 `site/`에 생성되며 커밋하지 않습니다. 작성 중인 문서를 미리 보려면 `serve`를 사용하세요.

```bash
"$VENV/bin/mkdocs" serve -a 127.0.0.1:8000
```

### 다른 파일에서 가져오는 내용

문서 페이지에는 저장소의 다른 파일에서 가져온 내용이 포함되어 있습니다. 표는 `cmd/docgen`이 생성한 `docs/_generated/`에서, 설정과 명령은 원본 파일의 `docs:<이름>:start`와 `docs:<이름>:end` 주석 사이에서 가져옵니다. 이 주석을 삭제하거나 이름을 변경하면 `mkdocs build --strict`가 실패하므로, 해당 내용을 가져오는 문서 페이지도 함께 수정해야 합니다.
