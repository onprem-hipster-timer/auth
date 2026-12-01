# 이메일 인증 화면

<img src="../../../assets/screens/verification.png" alt="인증 코드를 보냈다는 안내와 인증 코드 입력란, 인증하기와 코드 다시 받기 버튼이 있는 이메일 인증 화면" class="screen">

## 목적

메일로 받은 코드로 이메일 주소를 인증합니다. 인증하지 않은 계정은 로그인할 수 없습니다.

## 진입

| 진입 경로 | 주소에 붙는 값 |
| --- | --- |
| 회원 가입 화면이 가입 완료 뒤 보냄 | `flow`, `login_challenge` |
| 로그인 화면이 이메일 인증 전 계정의 로그인 뒤 보냄 | `flow`, `login_challenge` |
| 사용자가 직접 엶 | 없음 |

## 화면 요소

| 요소 | 요구 사항 |
| --- | --- |
| 이메일 입력 | 플로우의 `state`가 `choose_method`일 때 표시 |
| 인증 코드 입력 | `state`가 `sent_email`일 때 표시. `autocomplete="one-time-code"` |
| 인증 버튼 | 코드를 제출 |
| 코드 다시 받기 버튼 | 플로우의 `ui.nodes`에서 `email`의 값을 읽어 코드 요청을 다시 제출 |
| 로그인 링크 | [로그인 화면](login.md)으로 이동. `login_challenge`를 넘김 |
| 알림 영역 | 플로우의 메시지와 오류를 표시 |

## 처리 순서

1. 주소의 `flow`로 인증 플로우를 읽습니다. 없으면 새로 만듭니다.
2. 플로우의 메시지를 표시하고 `state`에 맞는 입력을 보입니다.
3. 이메일 또는 코드를 제출합니다.
4. `state`가 `passed_challenge`가 되면 인증을 마쳤다고 안내하고 로그인 화면으로 가게 합니다.

## 인터페이스

| 용도 | 요청 |
| --- | --- |
| 플로우 읽기 | `GET /identity/self-service/verification/flows?id=<flow>` |
| 플로우 생성 | `GET /identity/self-service/verification/browser` |
| 코드 요청 | `POST <ui.action>` `{"method":"code","email":"<이메일>","csrf_token":"<값>"}` |
| 코드 확인 | `POST <ui.action>` `{"method":"code","code":"<코드>","csrf_token":"<값>"}` |

## 응답 처리

모든 화면에 공통인 응답은 [공통 요구 사항](common.md#응답-처리)을 따릅니다.

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| 200(`ui.messages`에 오류) | 코드가 맞지 않음 | 메시지를 표시합니다. 상태 코드는 200입니다 |
| 200(`state`가 `passed_challenge`) | 인증 완료 | 완료 안내와 로그인 링크를 표시합니다 |
| 404 | 이메일 인증 전 로그인에서 연 플로우에 올바른 코드를 제출함 | 인증은 완료된 상태입니다. 플로우를 다시 읽어 `state`를 확인합니다 |
| 400 `address_not_accepted` | 인증을 요청할 수 없는 주소 | 다른 주소를 입력하게 합니다 |

## 화면 전환

| 조건 | 이동 |
| --- | --- |
| 인증 완료 뒤 로그인 링크 | [로그인 화면](login.md). `login_challenge`를 넘김 |

## 상태

| 플로우의 `state` | 화면 |
| --- | --- |
| `choose_method` | 이메일을 입력받아 코드를 요청합니다 |
| `sent_email` | 코드를 입력받아 확인합니다. 회원 가입 직후와 이메일 인증 전 로그인에서는 이 상태로 열립니다 |
| `passed_challenge` | 인증을 마쳤다고 안내하고 로그인 화면으로 가게 합니다 |

## 보안

!!! warning "코드 입력"
    코드는 제출 본문에만 넣습니다. 주소에 코드를 넣어 화면을 열지 않습니다.

??? note "코드 확인 횟수"
    코드 하나는 다섯 번까지 확인할 수 있고, 그 뒤에는 Kratos가 플로우를 거부합니다. 화면에서 따로 횟수를 세지 않습니다.

??? note "코드 다시 받기"
    코드 요청은 식별자별 [요청 제한](../../features/rate-limits.md)에 포함됩니다. 버튼을 연달아 눌러도 제한을 넘는 요청은 429로 응답합니다.

## 참조

| 자료 | 다루는 내용 | 기준 |
| --- | --- | --- |
| [Custom UI basic integration](https://www.ory.com/docs/kratos/bring-your-own-ui/custom-ui-basic-integration) | 코드로 하는 이메일 인증 | Ory 문서 최신판 |
| [Kratos API 명세](https://github.com/ory/kratos/blob/v26.2.0/spec/api.json) | `updateVerificationFlow`의 요청과 응답 | Kratos v26.2.0 |
