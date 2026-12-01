# 계정 복구 화면

<img src="../../../assets/screens/recovery.png" alt="복구 코드를 보냈다는 안내와 복구 코드 입력란이 있는 비밀번호 찾기 화면" class="screen">

## 목적

메일로 받은 코드로 본인을 확인합니다. 확인을 마치면 비밀번호를 바꿀 수 있는 세션이 만들어집니다.

## 진입

| 진입 경로 | 주소에 붙는 값 |
| --- | --- |
| 로그인 화면의 계정 복구 링크 | `login_challenge` |
| 설정 변경 화면의 계정 복구 링크 | `login_challenge` |

## 화면 요소

| 요소 | 요구 사항 |
| --- | --- |
| 이메일 입력 | 플로우의 `state`가 `choose_method`일 때 표시 |
| 복구 코드 입력 | `state`가 `sent_email`일 때 표시. `autocomplete="one-time-code"` |
| 확인 버튼 | 코드를 제출 |
| 코드 다시 받기 버튼 | 플로우의 `ui.nodes`에서 `email`의 값을 읽어 코드 요청을 다시 제출 |
| 로그아웃 버튼 | 플로우 생성이 `session_already_available`로 거부되었을 때 표시 |
| 로그인 링크 | [로그인 화면](login.md)으로 이동. `login_challenge`를 넘김 |
| 알림 영역 | 플로우의 메시지와 오류를 표시 |

## 처리 순서

1. 계정 복구 플로우를 만듭니다.
2. 브라우저에 세션이 있어 플로우가 만들어지지 않으면 [로그아웃](common.md#로그아웃)을 제공하고, 로그아웃한 뒤 다시 만듭니다.
3. 이메일을 제출해 코드를 요청합니다.
4. 코드를 제출합니다.
5. 확인이 완료되면 응답의 설정 플로우로 설정 변경 화면을 엽니다.

## 인터페이스

| 용도 | 요청 |
| --- | --- |
| 플로우 생성 | `GET /identity/self-service/recovery/browser` |
| 코드 요청 | `POST <ui.action>` `{"method":"code","email":"<이메일>","csrf_token":"<값>"}` |
| 코드 확인 | `POST <ui.action>` `{"method":"code","code":"<코드>","csrf_token":"<값>"}` |

## 응답 처리

모든 화면에 공통인 응답은 [공통 요구 사항](common.md#응답-처리)을 따릅니다.

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| 플로우 생성 400 `session_already_available` | 브라우저에 세션이 있음 | 로그아웃한 뒤 플로우를 다시 만듭니다 |
| 200(`state`가 `sent_email`) | 코드를 보냄 | 코드를 입력받습니다. 가입하지 않은 주소에도 같은 응답이 옵니다 |
| 200(`ui.messages`에 오류) | 코드가 맞지 않음 | 메시지를 표시합니다. 상태 코드는 200입니다 |
| 200(`continue_with`에 `show_settings_ui`) | 복구 완료. 복구 세션이 만들어졌습니다 | 그 항목의 `flow.id`를 읽습니다 |
| 400 `address_not_accepted` | 복구를 요청할 수 없는 주소 | 다른 주소를 입력하게 합니다 |

## 화면 전환

| 조건 | 이동 |
| --- | --- |
| 복구 완료 | [설정 변경 화면](settings.md). `flow`와 `login_challenge`를 넘김 |
| 로그인 링크 | [로그인 화면](login.md) |

## 보안

!!! warning "가입 여부 안내"
    가입하지 않은 주소로 복구를 요청해도 Kratos는 가입한 주소와 같은 응답을 보냅니다. 화면도 두 경우를 구분해 안내하지 않고, 코드를 보냈다는 같은 안내를 표시합니다.

!!! warning "복구 뒤의 세션"
    복구 코드를 확인하면 그 계정의 기존 세션이 모두 만료되고 새 세션이 만들어집니다. 이 세션은 비밀번호를 바꿀 수 있으므로, 화면은 곧바로 설정 변경 화면으로 이동합니다.

??? note "코드 확인 횟수"
    코드 하나는 다섯 번까지 확인할 수 있고, 그 뒤에는 Kratos가 플로우를 거부합니다.

## 참조

| 자료 | 다루는 내용 | 기준 |
| --- | --- | --- |
| [Account recovery and password reset](https://www.ory.com/docs/kratos/self-service/flows/account-recovery-password-reset) | 계정 복구 플로우, 복구 뒤 설정 변경으로의 이동 | Ory 문서 최신판 |
| [Kratos API 명세](https://github.com/ory/kratos/blob/v26.2.0/spec/api.json) | `updateRecoveryFlow`의 요청과 응답 | Kratos v26.2.0 |
