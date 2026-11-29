# 규칙 추가와 변경

policy 서비스의 검사는 `internal/policy/check.go`의 `CheckSteps`에 순서대로 놓여 있습니다. 요청은 앞 단계부터 보고, 처음 걸린 단계의 응답으로 답합니다.

## 단계 순서

`CheckSteps`에서 놓인 자리가 곧 순서입니다. 한 요청이 두 단계에 걸리면 앞 단계의 응답이 나가고, 요청 한도는 그 단계까지 온 요청만 셉니다. 앞 단계의 결과를 쓰는 단계는 그 뒤에 둡니다. 지금 순서는 [검사 순서](../operate/limits.md#검사-순서) 표에 있습니다.

## 테스트

단위 테스트는 `internal/policy`에 둡니다. Envoy가 보내는 ext_proc 메시지를 그대로 보내 응답을 확인합니다. 걸리는 요청과 걸리지 않는 요청, 그리고 다른 단계와 함께 걸릴 때 어느 응답이 먼저 나가는지를 봅니다.

통합 테스트는 결과가 Envoy나 실제 Kratos의 동작에 달린 경우에만 `integration/`에 둡니다. 본문 모으기, 시간 상한, 헤더, 경로 정규화가 그런 경우입니다.

## 변경에 따르는 작업

| 바꾼 것 | 함께 하는 일 |
| --- | --- |
| 검사 단계, 환경 변수, 상한이나 한도의 상수 | `go run ./cmd/docgen docs/_generated` |
| 주소, 경로, Envoy의 상한, `cmd/envoyconfig` | `go run ./cmd/envoyconfig deploy/envoy.json` |
| 새 환경 변수 | `env.go`의 `EnvVars`에 더합니다. 운영자가 정하는 값이면 `deploy/compose.yaml`과 `deploy/env.example`에도 더합니다 |
| 기존 표에 없는 새 값 | `cmd/docgen/main.go`의 `render`에 표를 더하고, 그 표를 실을 페이지에 넣습니다 |
| 바깥 호출을 더하거나 기다리는 시간을 늘림 | `internal/layout`의 `MessageTimeout`을 가장 늦은 답보다 길게 둡니다 |
| 운영자가 보는 동작 | [적용 가이드](../operate/architecture.md)의 설명 |

!!! warning "생성 파일"
    `deploy/envoy.json`과 `docs/_generated/`는 위 명령이 만듭니다. 다시 만들어 함께 커밋하지 않으면 `go test`와 CI의 생성 결과 비교 단계가 실패합니다.

!!! warning "MessageTimeout"
    policy 서비스의 답이 `MessageTimeout`보다 늦으면 Envoy가 그 요청을 넘기지 않고 끝냅니다.

마지막으로 [검사 실행](checks.md)의 검사를 모두 돌립니다.
