# 규칙 추가와 변경

policy 서비스의 검사 규칙은 `internal/policy`의 `CheckSteps`에 순서대로 놓인 단계입니다. 규칙을 더하거나 바꾸는 순서는 다음과 같습니다.

## 1. 단계의 자리 정하기

`check`는 `CheckSteps`를 앞에서부터 보고 처음 걸린 단계의 응답으로 답합니다. 새 단계는 응답이 겹치는 단계와의 앞뒤를 정해 넣습니다. 지금 순서는 [검사 순서](../operate/limits.md#검사-순서) 표에 있습니다.

앞 단계의 결과를 쓰는 단계는 그 뒤에 둡니다. 예를 들어 설정 제출의 요청 한도는 설정 제출의 세션 단계가 찾은 identity로 세고, Turnstile 단계는 앞 단계가 게스트 제출로 본 요청만 확인합니다.

## 2. 코드 놓기

- 판단하는 함수는 주제에 맞는 파일에 둡니다([internal/policy의 파일](structure.md#internalpolicy의-파일)). 같은 주제의 파일이 없으면 새 파일을 만듭니다.
- `CheckSteps`에 `CheckStep`을 넣습니다. `Name`, `Requests`(보는 요청과 하는 일), `Responses`(거절 응답), 켜고 끄는 환경 변수가 있으면 `Setting`, 그리고 판단 함수를 부르는 `refuse`를 채웁니다. `Requests`에는 숫자를 적지 않습니다. 숫자는 상수로 두고 표가 상수를 읽습니다.
- 새 거절 응답은 JSON 본문 상수와 `check.go`의 `Response` 값으로 둡니다. Kratos 오류와 같은 꼴(`{"error":{"id":...,"code":...,"status":...,"reason":...}}`)로 씁니다.
- 경로는 `r.submitPath`(쿼리 문자열을 떼고 소문자로 바꾸고 끝 슬래시를 뗀 값)를 `internal/layout`의 제출 경로 상수와 비교합니다. 다른 실행 파일도 쓸 경로나 값은 `internal/layout`에 둡니다.
- 본문은 셀프서비스 제출 경로로 가는 GET 밖의 요청(`readsBody`)에서만 옵니다. 그 밖의 요청에서 `refuse`가 받는 본문은 비어 있습니다.
- Kratos 응답을 봐야 하면 `onRequestHeaders`에서 그 요청의 응답 단계를 켭니다(`ModeOverride`).
- 새 환경 변수는 `env.go`의 `EnvVars`에 이름, 기본값, 효과와 함께 넣고 `cmd/policy`에서 그 값으로 읽습니다.

## 3. 테스트 쓰기

단위 테스트는 `internal/policy`의 같은 주제 `_test.go`에 씁니다. `streams`가 `Server`를 bufconn 위에 띄우고 ext_proc 스트림을 열어 주므로, Envoy가 보내는 메시지를 그대로 보내 응답을 확인합니다.

- 걸리는 요청과 걸리지 않는 요청을 모두 씁니다. 경로 표기(대소문자, 끝 슬래시), 메서드, 미디어 타입, 본문이 없는 제출을 나눕니다.
- 다른 단계와 함께 걸리는 요청으로 어느 응답이 먼저인지 확인합니다(`TestProcessRuleOrder`, `TestProcessGuestLoginRuleOrder`처럼).
- 바깥 호출이 있으면 `httptest` 서버로 느린 응답, 200이 아닌 응답, 읽을 수 없는 본문을 확인합니다.

통합 테스트는 결과가 Envoy나 실제 Kratos에 달린 경우에 `integration/`에 씁니다. 본문 버퍼링, 시간 상한, 헤더 지우기, 경로 정규화는 `integration_test.go`(`TestEnvoyWithPolicy`)에, 실제 Kratos 응답에 기대는 흐름은 `kratos_test.go`(`TestEnvoyWithKratos`)에 둡니다.

## 4. 생성 파일 다시 만들기

| 바꾼 것 | 다시 만들 파일 |
| --- | --- |
| `CheckSteps`, `EnvVars`, `ForwardedHeaders`, `internal/policy`나 `internal/layout`의 상수 | `go run ./cmd/docgen docs/_generated` |
| `cmd/envoyconfig`, `internal/layout`의 주소·경로·Envoy 상한 | `go run ./cmd/envoyconfig deploy/envoy.json` |

새 단계가 policy 서비스의 한 메시지 답을 늦추면(바깥 호출을 더하거나 시간 상한을 늘리면) `internal/layout`의 `MessageTimeout`이 가장 늦은 답보다 길게 남는지 봅니다. `RequestTimeout`은 그보다 깁니다.

## 5. 문서 고치기

운영자가 보는 동작이 바뀌면 [적용 가이드](../operate/architecture.md)의 설명을 고칩니다. 값은 표가 다시 만들어지므로 설명에 적지 않습니다.

마지막으로 [검사 실행](checks.md)의 검사를 모두 돌립니다.
