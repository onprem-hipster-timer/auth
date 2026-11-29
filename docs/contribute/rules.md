# 규칙 추가와 변경

policy 서비스의 검사 규칙은 `internal/policy`의 `CheckSteps`에 순서대로 놓인 단계입니다. 규칙을 더하거나 바꾸는 순서는 다음과 같습니다.

## 1. 단계 위치

`check`는 `CheckSteps`를 앞에서부터 보고 처음 걸린 단계의 응답으로 답합니다. 새 단계는 응답이 겹치는 단계와의 앞뒤를 정해 넣습니다. 지금 순서는 [검사 순서](../operate/limits.md#검사-순서) 표에 있습니다.

앞 단계의 결과를 쓰는 단계는 그 뒤에 둡니다. 예를 들어 설정 제출의 요청 한도는 설정 제출의 세션 단계가 찾은 identity로 세고, Turnstile 단계는 앞 단계가 게스트 제출로 본 요청만 확인합니다.

## 2. 코드 위치

- 판단하는 함수는 주제에 맞는 파일에 둡니다([internal/policy의 파일](structure.md#internalpolicy의-파일)). 같은 주제의 파일이 없으면 새 파일을 만듭니다.
- `CheckSteps`에 `CheckStep`을 넣습니다. `Name`, `Requests`(보는 요청과 하는 일), `Responses`(거절 응답), 켜고 끄는 환경 변수가 있으면 `Setting`, 그리고 판단 함수를 부르는 `refuse`를 채웁니다. `Requests`에는 숫자를 적지 않습니다. 숫자는 상수로 두고 표가 상수를 읽습니다.
- 새 거절 응답은 두 곳에 둡니다. JSON 본문 상수는 그 응답으로 답하는 판단 함수와 같은 파일에(예: `invalidIdentifierJSON`은 `body.go`, `settingsForbiddenJSON`은 `session.go`), 상태와 본문을 묶은 `Response` 값은 `check.go`의 응답 목록에 둡니다.
- 응답 본문의 꼴은 둘입니다. 400, 403, 503 응답은 Kratos 오류와 같은 꼴(`{"error":{"id":...,"code":...,"status":...,"reason":...}}`)이고, 요청 한도의 429와 whoami에 닿지 않을 때의 502는 `{"detail":...}` 꼴입니다(429는 `retry_after`도 담습니다). 응답마다 본문은 [거절 응답 본문](../operate/limits.md#거절-응답-본문) 표에 있습니다.
- 식별자나 이메일을 읽을 때는 `body.go`의 `submittedIdentifiers`를 씁니다. 제출 경로마다 식별자 자리(로그인 `identifier`·`password_identifier`, 가입 `traits.email`, 인증·복구 `email`)에서 값을 찾아 돌려줍니다.
- 경로는 `r.submitPath`(쿼리 문자열을 떼고 소문자로 바꾸고 끝 슬래시를 뗀 값)를 `internal/layout`의 제출 경로 상수와 비교합니다. 다른 실행 파일도 쓸 경로나 값은 `internal/layout`에 둡니다.
- 본문은 셀프서비스 제출 경로로 가는 GET 밖의 요청(`readsBody`)에서만 옵니다. 그 밖의 요청에서 `refuse`가 받는 본문은 비어 있습니다.
- Kratos 응답을 봐야 하면 `onRequestHeaders`에서 그 요청의 응답 단계를 켭니다(`ModeOverride`).
- 새 환경 변수는 `env.go`의 `EnvVars`에 이름, 기본값, 효과와 함께 넣고 `cmd/policy`에서 그 `EnvVar`의 `Value`나 `Bool`로 읽습니다. 운영자가 정해야 하는 값이면 `deploy/compose.yaml`의 `policy` 서비스와 `deploy/env.example`에도 더합니다.
- 새 상한이나 한도 같은 값은 숫자를 상수로 둡니다. 여러 실행 파일이 쓰면 `internal/layout`에, policy 서비스만 쓰면 `internal/policy`에 내보낸 상수로 둡니다. 문서에 실을 값이면 [새 값의 표](#새-값의-표)를 따릅니다.

## 3. 테스트

단위 테스트는 `internal/policy`의 같은 주제 `_test.go`에 씁니다. Envoy가 보내는 메시지를 ext_proc 스트림으로 그대로 보내 응답을 확인합니다. 새 규칙의 테스트가 쓰는 도우미는 다음과 같습니다.

| 도우미 | 파일 | 하는 일 |
| --- | --- | --- |
| `streams`, `open` | `server_test.go` | `Server`를 bufconn 위에 띄우고 ext_proc 스트림을 엽니다 |
| `requestHeaders`, `requestBody`, `headerMap`, `exchange` | `server_test.go` | Envoy가 보내는 메시지를 만들고, 보내고 답을 받습니다 |
| `submitBody` | `body_test.go` | 요청 헤더를 보내 본문을 모아 받게 한 뒤 본문을 보내고 답을 받습니다 |
| `submitWith` | `guest_test.go` | 요청 헤더(`X-Forwarded-For`와 덧붙인 헤더 쌍 포함)를 보내고, 헤더 단계에서 거절하지 않으면 본문을 보내 답을 받습니다 |
| `assertForwarded` | `guest_test.go` | 본문 단계에서 거절하지 않고 넘겼는지 봅니다 |
| `newTestLimiter`, `newTestStore`, `clock` | `limit_test.go` | 시각을 손으로 옮기는 `SubmitLimiter`와 `MemoryLimitStore` |
| `assertRateLimited` | `limit_test.go` | 처음 거절된 요청의 429 응답 본문과 헤더를 봅니다 |
| `whoami`, `newSettingsServer` | `session_test.go` | 기록용 Kratos whoami와 그것을 부르는 `Server` |
| `siteverify`, `newGuestStreams` | `turnstile_test.go`, `guest_test.go` | 기록용 Turnstile siteverify와 게스트 규칙을 켠 `Server` |

- 걸리는 요청과 걸리지 않는 요청을 모두 씁니다. 경로 표기(대소문자, 끝 슬래시), 메서드, 미디어 타입, 본문이 없는 제출을 나눕니다.
- 다른 단계와 함께 걸리는 요청으로 어느 응답이 먼저인지 확인합니다(`TestProcessRuleOrder`, `TestProcessGuestLoginRuleOrder`처럼).
- 바깥 호출이 있으면 `httptest` 서버로 느린 응답, 200이 아닌 응답, 읽을 수 없는 본문을 확인합니다.

통합 테스트는 결과가 Envoy나 실제 Kratos에 달린 경우에 `integration/`에 씁니다. 본문 버퍼링, 시간 상한, 헤더 지우기, 경로 정규화는 이름이 `TestEnvoyWithPolicy`로 시작하는 테스트로 주제별 파일(`routing_test.go`, `body_test.go`, `timeout_test.go` 등)에 두고, 기록용 서버와 policy 서비스는 `policy_test.go`의 `startPolicy`로 띄웁니다. 실제 Kratos 응답에 기대는 흐름은 이름이 `TestEnvoyWithKratos`로 시작하는 테스트로 `kratos_test.go`, `kratos_guest_test.go`, `kratos_path_test.go`에 두고, policy 서비스는 `startKratosPolicy`로 띄웁니다. 두 실행의 `-run`은 이름의 앞부분으로 테스트를 고릅니다.

## 4. 생성 파일 갱신

| 바꾼 것 | 다시 만들 파일 |
| --- | --- |
| `CheckSteps`, `EnvVars`, `ForwardedHeaders`, `internal/policy`나 `internal/layout`의 상수, `cmd/docgen` | `go run ./cmd/docgen docs/_generated` |
| `cmd/envoyconfig`, `internal/layout`의 주소·경로·Envoy 상한 | `go run ./cmd/envoyconfig deploy/envoy.json` |

새 단계가 policy 서비스의 한 메시지 답을 늦추면(바깥 호출을 더하거나 시간 상한을 늘리면) `internal/layout`의 `MessageTimeout`이 가장 늦은 답보다 길게 남는지 봅니다. `RequestTimeout`은 그보다 깁니다.

### 새 값의 표

기존 표에 넣을 수 없는 새 값은 `cmd/docgen`에 표를 더합니다.

1. `cmd/docgen/main.go`에 행 목록(`[][]string`, 첫 행이 머리)을 돌려주는 함수를 만들고, 값은 상수에서 읽습니다.
2. `render`의 파일 목록에 `"<이름>.md": <함수>()`를 더합니다.
3. `go run ./cmd/docgen docs/_generated`로 파일을 만들고 커밋합니다. 커밋하지 않으면 `cmd/docgen/main_test.go`가 디렉터리의 파일 목록이 생성 결과와 다르다고 실패하고, CI의 비교 단계도 새 파일을 보고 실패합니다.
4. 표를 실을 페이지에 `include-markdown` 지시문으로 `../_generated/<이름>.md`를 넣습니다.

## 5. 문서 갱신

운영자가 보는 동작이 바뀌면 [적용 가이드](../operate/architecture.md)의 설명을 고칩니다. 값은 표가 다시 만들어지므로 설명에 적지 않습니다. 새 값의 표를 만들었으면 그 표를 실을 페이지도 함께 고칩니다.

마지막으로 [검사 실행](checks.md)의 검사를 모두 돌립니다.
