# 회원 가입 화면

<img src="../../../assets/screens/registration.png" alt="이메일과 비밀번호가 입력된 회원 가입 화면" class="screen">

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

## 보안

!!! warning "가입 여부 안내"
    이미 가입한 이메일로 가입하면 Kratos가 그 사실을 메시지(4000007)로 알립니다. 가입 화면에서는 이메일의 가입 여부가 드러납니다.

!!! warning "비밀번호 조건"
    비밀번호의 길이와 유출 여부는 Kratos가 확인해 메시지로 알립니다. 화면에서 확인을 통과했더라도 Kratos의 응답을 기준으로 처리합니다.

??? note "자동 완성"
    비밀번호 입력에 `autocomplete="new-password"`를 지정하면 비밀번호 관리자가 새 비밀번호를 제안하고 저장합니다.

??? note "가입 직후의 상태"
    가입한 계정은 이메일을 인증하기 전까지 로그인할 수 없습니다. 가입 응답에는 세션이 없습니다.

## 참조

| 자료 | 다루는 내용 | 기준 |
| --- | --- | --- |
| [Self-service flows](https://www.ory.com/docs/kratos/self-service) | 셀프서비스 플로우의 공통 동작 | Ory 문서 최신판 |
| [Kratos API 명세](https://github.com/ory/kratos/blob/v26.2.0/spec/api.json) | `updateRegistrationFlow`의 요청과 응답 | Kratos v26.2.0 |
