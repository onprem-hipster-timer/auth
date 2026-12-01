# 회원 가입 화면

<img src="../../../assets/screens/registration.png" alt="이메일과 비밀번호가 입력된 회원 가입 화면" width="240">

## 목적

이메일과 비밀번호로 계정을 만듭니다. 가입한 뒤에는 로그인되지 않으며 이메일 인증으로 이어집니다.

## 진입

| 진입 경로 | 주소에 붙는 값 |
| --- | --- |
| 로그인 화면의 회원 가입 링크 | `login_challenge` |

## 화면 요소

| 요소 | 요구 사항 |
| --- | --- |
| 이메일 입력 | `autocomplete="username"` |
| 비밀번호 입력 | `autocomplete="new-password"` |
| 가입 버튼 | 플로우의 `ui.action`에 제출 |
| 로그아웃 버튼 | 플로우 생성이 `session_already_available`로 거부되었을 때 표시 |
| 로그인 링크 | [로그인 화면](login.md)으로 이동. `login_challenge`를 넘김 |
| 알림 영역 | 플로우의 메시지와 오류를 표시 |

## 처리 순서

1. 회원 가입 플로우를 만듭니다.
2. 브라우저에 세션이 있어 플로우가 만들어지지 않으면 [로그아웃](common.md#로그아웃)을 제공하고, 로그아웃한 뒤 다시 만듭니다.
3. 사용자가 입력한 이메일과 비밀번호를 제출합니다.
4. 가입이 완료되면 응답의 인증 플로우로 이메일 인증 화면을 엽니다.

## 인터페이스

| 용도 | 요청 |
| --- | --- |
| 플로우 생성 | `GET /identity/self-service/registration/browser` |
| 제출 | `POST <ui.action>` `{"method":"password","traits":{"email":"<이메일>"},"password":"<비밀번호>","csrf_token":"<값>"}` |

## 응답 처리

모든 화면에 공통인 응답은 [공통 요구 사항](common.md#응답-처리)을 따릅니다.

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| 플로우 생성 400 `session_already_available` | 브라우저에 세션이 있음 | 로그아웃한 뒤 플로우를 다시 만듭니다 |
| 제출 200 | 계정 생성. 로그인되지는 않습니다 | `continue_with`에서 `action`이 `show_verification_ui`인 항목을 찾아 그 `flow.id`를 읽습니다. 이 항목이 배열의 첫 번째가 아닐 수 있습니다 |
| 제출 400(플로우 본문) | 이미 가입한 이메일, 쓸 수 없는 비밀번호 | 메시지를 표시합니다 |
| 제출 400 `invalid_identifier` | 이메일에 ASCII가 아닌 문자가 있음 | 이메일을 다시 입력하게 합니다 |

## 화면 전환

| 조건 | 이동 |
| --- | --- |
| 가입 완료 | [이메일 인증 화면](verification.md). `flow`와 `login_challenge`를 넘김 |
| 로그인 링크 | [로그인 화면](login.md) |
