# 2단계 인증 화면

`SECOND_FACTOR_ENABLED`를 켠 배포에서 로그인 사이트가 갖출 화면과 요청입니다([2단계 인증](../../features/second-factor.md)). 아래는 최소한의 권장 사항입니다.

## 갖출 화면

| 화면 | 하는 일 |
| --- | --- |
| 2단계 로그인 | 1단계 인증 뒤 TOTP 코드나 복구 코드를 받습니다 |
| 2단계 인증 등록 | 설정 플로우로 TOTP를 등록하고 해제합니다 |
| 복구 코드 | 복구 코드를 만들어 보여 주고 확정하며, 해제합니다 |

세 화면 모두 [로그인 화면](login.md)과 [설정 변경 화면](settings.md)처럼 Kratos 플로우를 만들어 그 `ui.action`에 제출합니다.

## 2단계 로그인

등록한 회원의 1단계 인증 제출에 Kratos는 422 `browser_location_change_required`로 답합니다. `redirect_browser_to`는 `aal=aal2`를 붙인 로그인 플로우 생성 주소입니다. `login_challenge`가 있던 로그인이면 이 주소에도 있습니다.

| 용도 | 요청 |
| --- | --- |
| 플로우 생성 | `GET /identity/self-service/login/browser?aal=aal2` (`login_challenge`, `return_to`, `refresh=true`를 함께 붙일 수 있음) |
| TOTP 제출 | `POST <ui.action>` `{"method":"totp","totp_code":"<6자리>","csrf_token":"<값>"}` |
| 복구 코드 제출 | `POST <ui.action>` `{"method":"lookup_secret","lookup_secret":"<코드>","csrf_token":"<값>"}` |

플로우의 `ui.nodes`에 `totp` 그룹이 있으면 TOTP를, `lookup_secret` 그룹이 있으면 복구 코드를 받습니다. 둘 다 없으면 회원이 2단계 인증을 등록하지 않은 것입니다.

제출이 끝나면 `login_challenge`가 있던 로그인은 422 `browser_location_change_required`로 인가 요청에 돌아가는 주소를 받습니다. 그 밖에는 200과 세션을 받습니다.

## 2단계 인증 등록

설정 플로우의 `totp` 그룹에 등록용 QR 코드(`totp_qr`)와 비밀 키(`totp_secret_key`)가 있습니다. 이미 등록한 회원이면 해제 버튼(`totp_unlink`)이 있습니다.

| 용도 | 요청 |
| --- | --- |
| 플로우 생성 | `GET /identity/self-service/settings/browser` (`return_to`를 붙일 수 있음) |
| 등록 | `POST <ui.action>` `{"method":"totp","totp_code":"<6자리>","csrf_token":"<값>"}` |
| 해제 | `POST <ui.action>` `{"method":"totp","totp_unlink":true,"csrf_token":"<값>"}` |

## 복구 코드

| 용도 | 요청 |
| --- | --- |
| 만들기 | `POST <ui.action>` `{"method":"lookup_secret","lookup_secret_regenerate":true,"csrf_token":"<값>"}` |
| 확정 | `POST <ui.action>` `{"method":"lookup_secret","lookup_secret_confirm":true,"csrf_token":"<값>"}` |
| 보기 | `POST <ui.action>` `{"method":"lookup_secret","lookup_secret_reveal":true,"csrf_token":"<값>"}` |
| 해제 | `POST <ui.action>` `{"method":"lookup_secret","lookup_secret_disable":true,"csrf_token":"<값>"}` |

만들기 응답의 `lookup_secret_codes` 노드(`attributes.text.context.secrets`)에 코드가 있습니다. 확정하기 전에는 쓸 수 없습니다.

## 제출 헤더

2단계 인증 제출(위 표의 `POST`)은 모두 `X-Turnstile-Token` 헤더에 Turnstile 토큰을 담습니다. 토큰은 한 번만 쓸 수 있으므로 제출마다 새로 받습니다. 위젯의 `action`은 확인하지 않습니다.

## 응답 처리

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| 403 `verification_failed` | Turnstile 토큰이 없거나 통과하지 못함 | 새 토큰을 받아 다시 제출합니다 |
| 503 `verification_unavailable` | Turnstile을 확인할 수 없음 | 잠시 뒤 다시 제출하게 안내합니다 |
| 400(플로우 본문) | 틀린 코드, 이미 쓴 복구 코드 | 메시지를 표시합니다 |
| 403 `session_aal2_required` | 2단계 인증을 마치지 않은 세션 | 2단계 로그인 화면으로 가게 합니다 |
| 403 `session_refresh_required` | 최근에 로그인하지 않은 세션의 설정 변경 | `refresh=true`로 다시 로그인하게 합니다 |
| 403 `settings_require_email_recovery` | 게스트 세션의 2단계 인증 설정 변경 | 게스트에게는 2단계 인증 화면을 보이지 않습니다 |

`session_aal2_required`의 `redirect_browser_to`에 붙는 `return_to`는 Kratos가 받은 요청 주소로 만들며, Envoy가 뗀 `/identity` 접두사가 빠질 수 있습니다. 화면은 이 주소를 그대로 따르지 않고, 돌아올 화면의 주소를 `return_to`로 붙여 2단계 로그인 플로우를 직접 만듭니다.

`return_to`로 쓸 주소는 Kratos의 `selfservice.allowed_return_urls`에 있어야 합니다([운영자가 정할 설정](../../features/second-factor.md#운영자가-정할-설정)).

## URL client_id 클라이언트의 로그인

[URL client_id](../../features/client-id-metadata.md) 클라이언트의 인가는 10분 안에 마친 2단계 인증이 있어야 수락됩니다. 로그인 플로우의 `oauth2_login_request.client.owner`가 `client-id-metadata-document`이면 이 클라이언트입니다.

Hydra는 이 클라이언트의 로그인 요청을 언제나 `skip`이 `false`로 보냅니다. 로그인 화면은 이 클라이언트의 로그인을 다음 순서로 받습니다.

1. `login_challenge`로 로그인 플로우를 만들어 `oauth2_login_request.client.owner`를 봅니다.
2. 세션이 있으면(`/identity/sessions/whoami`가 200이나 403 `session_aal2_required`) `login/browser?refresh=true&aal=aal2&login_challenge=<값>`으로 플로우를 다시 만들고 2단계 인증만 받습니다.
3. 세션이 없으면 1단계 인증을 받습니다. 등록한 회원은 Kratos가 2단계 로그인으로 보냅니다.
4. 2단계 로그인 플로우에 `totp`, `lookup_secret` 그룹이 없으면 2단계 인증을 등록하지 않은 회원입니다. 등록 화면으로 보내 등록한 뒤 2로 돌아옵니다.

비밀번호만 다시 받는 `refresh=true` 로그인은 2단계 인증 시각을 새로 하지 않습니다. 2단계 인증 없이 인가로 넘어가면 인가 화면이 403 `second_factor_required`를 받고 2단계 인증을 받으러 다시 이 화면으로 옵니다([2단계 인증 요구](consent.md#2단계-인증-요구)).

## 참조

| 자료 | 다루는 내용 |
| --- | --- |
| [Multi-factor authentication](https://www.ory.com/docs/kratos/mfa/overview) | Kratos의 2단계 인증과 AAL |
| [Kratos API 명세](https://github.com/ory/kratos/blob/v26.2.0/spec/api.json) | `updateLoginFlow`, `updateSettingsFlow`의 요청과 응답 |
