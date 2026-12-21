# 규칙 추가와 변경

policy 서비스의 검사 규칙은 `internal/policy/check.go`의 `CheckSteps`에 순서대로 정의되어 있고, 각 단계의 내용은 같은 디렉터리의 `steps_*.go`에 있습니다. 요청은 첫 단계부터 차례로 검사되며, 처음으로 거부한 단계의 응답이 반환됩니다.

## 거절 응답

policy 서비스와 인가 서비스가 반환하는 오류 응답은 모두 `internal/apierror/catalog.go`의 목록에서 만듭니다. 새 거절 응답은 이 목록에 id, 상태, 문구를 추가하고, `catalog_test.go`에 기대하는 본문을 그대로 적습니다. 응답하는 서비스의 목록(`apierror.Policy` 또는 `apierror.Consent`)에도 이름을 추가하고, 그 응답이 나오는 요청을 `internal/extproc/extproctest/refusals_test.go`의 `TestProcessRefusals`나 `internal/consent/handler_refusals_test.go`의 `TestRefusals`에 추가합니다. 목록에만 있고 요청이 없는 응답은 테스트가 실패합니다. 본문의 JSON은 형식(`Error`, `Detail`, `RetryDetail`, `TargetErrors`)이 생성하므로 상태 코드를 본문에 따로 적지 않습니다. 검사 단계가 반환하는 응답은 `CheckSteps`의 `Responses`에도 추가해야 [응답](../reference/responses.md) 표에 나타납니다.

## 단계 순서

`CheckSteps`에 정의된 순서가 곧 검사 순서입니다. 하나의 요청이 두 단계에서 거부될 수 있다면 앞 단계의 응답이 반환됩니다. 앞 단계의 결과를 사용하는 단계는 반드시 그 뒤에 배치해야 합니다. 현재 순서는 [검사 순서](../flow/checks.md) 표에서 확인할 수 있습니다.

## 테스트

단위 테스트는 `internal/extproc/extproctest`에 작성합니다. Envoy가 보내는 ext_proc 메시지를 그대로 전송하고 응답을 검증하는 방식입니다. 소스 파일 하나의 함수를 확인하는 테스트는 그 소스 파일 옆에 작성합니다([테스트 파일 배치](checks.md#테스트-파일-배치)). 요청 제한처럼 시각에 따라 결과가 달라지는 테스트는 `ratelimit.WithClock`으로 시계를 지정합니다. 거부되는 요청과 통과하는 요청을 모두 확인하고, 다른 단계와 동시에 해당하는 요청에서 어느 응답이 반환되는지도 확인합니다.

통합 테스트는 결과가 Envoy나 실제 Kratos의 동작에 따라 달라지는 경우에만 `integration/`에 작성합니다. 본문 버퍼링, 시간 제한, 헤더 처리, 경로 정규화가 여기에 해당합니다.

## 변경 후속 작업

| 변경한 내용 | 함께 해야 하는 작업 |
| --- | --- |
| 검사 단계, 환경 변수, 제한 값 상수, 거절 응답 | `go run ./cmd/docgen docs/_generated` 실행 |
| 주소, 경로, Envoy 제한 값, `internal/config/envoyconfig` | `go run ./cmd/envoyconfig deploy/envoy.json` 실행 |
| 환경 변수 추가 | `internal/config/envvar/envvar.go`의 `Policy`(policy 서비스가 읽는 값) 또는 `Config`(설정 생성 단계가 읽는 값), `deploy/compose.yaml`의 해당 서비스, `deploy/kubernetes/`의 해당 컨테이너, `deploy/env.example`에 모두 추가합니다. `env.example`에는 변수 바로 위에 설명 주석을 한 줄 작성합니다 |
| `deploy/compose.yaml`의 `kratos`, `hydra` 서비스 `environment`에 값 추가 | `cmd/policy/environment.go`의 `composeEnvironment`가 같은 값을 만들게 하고, `internal/config/kratosconfig`나 `internal/config/hydraconfig`의 `EnvironmentKeys`에 그 변수의 설정 키를 추가합니다. Kubernetes의 Kratos, Hydra는 이 값을 `config`가 쓰는 파일로 받습니다 |
| 기존 표에 없는 값 추가 | `cmd/docgen/main.go`의 `render`에 표를 추가하고, 해당 표를 보여 줄 문서 페이지에 포함시킵니다 |
| Kratos, Hydra 버전, 사용하는 API 스키마 | [Kratos, Hydra API 타입](dependencies.md#kratos-hydra-api-타입)의 순서로 `api.json`과 타입을 다시 생성합니다 |
| 제출 본문에서 읽는 필드 | 규칙은 `internal/policy/internal/submission`의 `Submission`이 제공하는 함수(`Method`, `LoginIdentifiers`, `Email`, `TraitsEmail`, `TraitsHandle`)로만 본문을 읽습니다. 새 필드를 읽으려면 `submission/dto.go`에 읽는 함수를 추가하고, 규칙에서 본문을 직접 해석하지 않습니다 |
| policy 서비스나 인가 서비스가 기대는 Kratos, Hydra 설정 | `internal/config/kratosconfig`나 `internal/config/hydraconfig`가 만드는 추가 설정에 넣습니다. 추가 설정의 키는 `kratos.env`, `hydra.env`에서 자동으로 거절되고 [고정된 설정](../reference/ory.md#고정된-설정) 표에 나타납니다. `deploy/compose.yaml`의 `environment`로 넣는 값은 `ComposeEnvironment`에도 추가합니다 |
| 외부 호출 추가, 대기 시간 증가 | `internal/config/layout`의 `MessageTimeout`이 가장 오래 걸리는 응답보다 길어야 합니다 |
| 운영자에게 영향을 주는 동작 | [기능](../features/proxy.md)과 [참조](../reference/env.md) 문서의 해당 설명을 수정합니다 |

!!! warning "생성 파일 커밋"
    `deploy/envoy.json`과 `docs/_generated/`는 위 명령으로 생성하는 파일입니다. 다시 생성해 함께 커밋하지 않으면 `go test`와 CI의 생성 결과 비교 단계가 실패합니다.

!!! warning "MessageTimeout"
    policy 서비스의 응답이 `MessageTimeout`보다 늦으면 Envoy는 요청을 전달하지 않고 오류로 응답합니다.

작업을 마치면 [검사 실행](checks.md)의 검사를 모두 실행하세요.
