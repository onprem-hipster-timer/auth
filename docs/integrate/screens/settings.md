# 설정 변경 화면

<img src="../../../assets/screens/settings.png" alt="본인 확인을 마쳤다는 안내와 새 비밀번호 입력란이 있는 비밀번호 변경 화면" class="screen">

## 목적

계정 복구로 본인을 확인한 사용자의 새 비밀번호를 받습니다. 비밀번호는 계정 복구로 만든 세션에서만 바꿀 수 있습니다([비밀번호 변경](../../flow/login.md#비밀번호-변경)).

## 진입

| 진입 경로 | 주소에 붙는 값 |
| --- | --- |
| 계정 복구 화면이 복구 완료 뒤 보냄 | `flow`, `login_challenge` |

## 화면 요소

| 요소 | 요구 사항 |
| --- | --- |
| 새 비밀번호 입력 | `autocomplete="new-password"` |
| 변경 버튼 | 플로우의 `ui.action`에 제출 |
| 로그인 링크 | [로그인 화면](login.md)으로 이동. `login_challenge`를 넘김 |
| 계정 복구 링크 | [계정 복구 화면](recovery.md)으로 이동 |
| 알림 영역 | 플로우의 메시지와 오류를 표시 |

## 처리 순서

1. 주소의 `flow`로 설정 플로우를 읽습니다. 없으면 새로 만듭니다.
2. 플로우의 메시지를 표시합니다.
3. 사용자가 입력한 새 비밀번호를 제출합니다.
4. `state`가 `success`가 되면 변경을 마쳤다고 안내하고 로그인 화면으로 가게 합니다.

## 인터페이스

| 용도 | 요청 |
| --- | --- |
| 플로우 읽기 | `GET /identity/self-service/settings/flows?id=<flow>` |
| 플로우 생성 | `GET /identity/self-service/settings/browser` |
| 제출 | `POST <ui.action>` `{"method":"password","password":"<새 비밀번호>","csrf_token":"<값>"}` |

## 응답 처리

모든 화면에 공통인 응답은 [공통 요구 사항](common.md#응답-처리)을 따릅니다.

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| 플로우 생성 401 `session_inactive` | 세션이 없음 | 계정 복구 화면으로 가게 합니다 |
| 제출 200(`state`가 `success`) | 비밀번호 변경 완료 | 완료 안내와 로그인 링크를 표시합니다 |
| 제출 400(플로우 본문) | 쓸 수 없는 비밀번호 | 메시지를 표시합니다 |
| 플로우 생성 403 `session_aal2_required` | 2단계 인증을 등록한 회원이 2단계 인증을 마치지 않음 | [2단계 로그인](second-factor.md#2단계-로그인)으로 가게 합니다 |
| 제출 403 `settings_require_email_recovery` | 계정 복구로 만든 세션이 아님 | 계정 복구 화면으로 가게 합니다 |

## 화면 전환

| 조건 | 이동 |
| --- | --- |
| 변경 완료 뒤 로그인 링크 | [로그인 화면](login.md). `login_challenge`를 넘김 |
| 세션이 없거나 복구 세션이 아님 | [계정 복구 화면](recovery.md) |

## 보안

!!! warning "비밀번호를 바꿀 수 있는 세션"
    비밀번호 변경은 계정 복구로 만든 세션에서만 허용됩니다. 2단계 인증을 등록한 회원은 복구 뒤 2단계 인증을 마친 세션에서 바꿀 수 있습니다. 화면은 세션의 종류를 직접 판단하지 않고, 403 `settings_require_email_recovery` 응답을 받으면 계정 복구 화면으로 가게 합니다.

!!! warning "변경 뒤의 세션"
    비밀번호를 바꾸면 변경에 사용한 세션을 제외한 다른 세션이 모두 만료됩니다. 화면은 변경을 마친 뒤 로그인 화면으로 가게 합니다.

??? note "자동 완성"
    새 비밀번호 입력에 `autocomplete="new-password"`를 지정합니다. 예시 화면은 비밀번호 관리자가 계정을 알 수 있도록 숨긴 이메일 입력(`autocomplete="username"`)을 함께 둡니다.

## 참조

| 자료 | 다루는 내용 |
| --- | --- |
| [Self-service flows](https://www.ory.com/docs/kratos/self-service) | 셀프서비스 플로우의 공통 동작 |
| [Kratos API 명세](https://github.com/ory/kratos/blob/v26.2.0/spec/api.json) | `updateSettingsFlow`의 요청과 응답 |
