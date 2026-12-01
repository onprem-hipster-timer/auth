# 화면 요구 사항

로그인, 회원 가입, 이메일 인증, 계정 복구, 설정 변경, 오류, 승인 화면은 운영자가 만들어 제공하는 웹 페이지입니다. Kratos와 Hydra가 브라우저를 화면의 주소로 보내고, 화면은 auth에 요청해 사용자의 입력을 처리합니다. 이 문서는 화면을 직접 만들 때 화면마다 구현해야 하는 것을 정리합니다.

저장소의 `examples/screens/`에 이 요구 사항을 구현한 예시 화면이 있습니다. 화면을 웹 서버에 올리고 auth에 연결하는 순서는 [화면 배포](../start/screens.md)에 있습니다.

## 화면과 설정

화면마다 주소를 설정 항목에 지정합니다. Kratos와 Hydra는 그 주소 뒤에 쿼리 문자열을 붙여 브라우저를 보냅니다.

| 설정 | 예시 화면 | 브라우저가 오는 경우 | 붙는 쿼리 문자열 |
| --- | --- | --- | --- |
| `KRATOS_LOGIN_UI_URL` | `login.html` | Hydra가 인가 요청을 받았을 때 | `login_challenge` |
| `KRATOS_REGISTRATION_UI_URL` | `registration.html` | 로그인 화면의 회원 가입 링크 | 화면이 정함 |
| `KRATOS_VERIFICATION_UI_URL` | `verification.html` | 회원 가입 직후, 이메일 인증 전 로그인 | `flow` |
| `KRATOS_RECOVERY_UI_URL` | `recovery.html` | 로그인 화면의 계정 복구 링크 | 화면이 정함 |
| `KRATOS_SETTINGS_UI_URL` | `settings.html` | 계정 복구 코드를 제출한 뒤 | `flow` |
| `KRATOS_ERROR_UI_URL` | `error.html` | Kratos가 플로우를 진행할 수 없을 때 | `id` |
| `CONSENT_UI_URL` | `consent.html` | 사용자의 승인이 필요한 클라이언트의 인가 요청 | `consent_challenge` |

- 비워 둔 Kratos 화면 주소는 `AUTH_PUBLIC_URL/`이 됩니다. 그 주소에는 화면이 없으므로 브라우저는 404를 받습니다.
- `CONSENT_UI_URL`을 비워 두면 승인이 필요한 클라이언트의 인가 요청이 거부됩니다([승인 화면](../features/consent.md#승인-화면)).
- 한 페이지가 여러 화면을 맡아도 됩니다. 그 경우 여러 설정에 같은 주소를 지정하고 페이지가 쿼리 문자열로 구분합니다.

## 예시 화면

`examples/screens/`의 예시는 프레임워크와 빌드 없이 동작하는 HTML, CSS, JavaScript입니다.

| 파일 | 내용 |
| --- | --- |
| `config.js` | auth 주소(`AUTH_URL`). 이 값과 각 HTML의 `Content-Security-Policy`에 있는 `connect-src`를 함께 바꿉니다 |
| `auth.js` | 화면들이 함께 쓰는 요청과 응답 처리, 메시지 문구 |
| `<화면>.html`, `<화면>.js` | 화면별 페이지 |
| `style.css` | 모양 |

휴대폰 크기(390 × 844)에서 본 예시 화면입니다.

| 로그인 | 로그인 오류 | 회원 가입 | 이메일 인증 |
| :---: | :---: | :---: | :---: |
| <img src="../../assets/screens/login.png" alt="이메일과 비밀번호 입력란, 로그인하기 버튼, 회원 가입과 비밀번호 찾기 링크가 있는 로그인 화면" width="190"> | <img src="../../assets/screens/login-error.png" alt="이메일 또는 비밀번호가 맞지 않습니다라는 안내가 표시된 로그인 화면" width="190"> | <img src="../../assets/screens/registration.png" alt="이메일과 비밀번호가 입력된 회원 가입 화면" width="190"> | <img src="../../assets/screens/verification.png" alt="인증 코드를 보냈다는 안내와 인증 코드 입력란, 인증하기와 코드 다시 받기 버튼이 있는 이메일 인증 화면" width="190"> |

| 계정 복구 | 비밀번호 변경 | 승인 | 오류 |
| :---: | :---: | :---: | :---: |
| <img src="../../assets/screens/recovery.png" alt="복구 코드를 보냈다는 안내와 복구 코드 입력란이 있는 비밀번호 찾기 화면" width="190"> | <img src="../../assets/screens/settings.png" alt="본인 확인을 마쳤다는 안내와 새 비밀번호 입력란이 있는 비밀번호 변경 화면" width="190"> | <img src="../../assets/screens/consent.png" alt="클라이언트 이름과 허용하면 클라이언트가 할 수 있는 일의 목록, 허용하기와 거부하기 버튼이 있는 승인 화면" width="190"> | <img src="../../assets/screens/error.png" alt="요청을 처리하지 못했다는 안내와 오류 ID, 영어 오류 설명이 표시된 오류 화면" width="190"> |

## 공통 요구 사항

모든 화면에 적용됩니다.

| 항목 | 요구 사항 |
| --- | --- |
| 화면의 주소 | https이고 `AUTH_PUBLIC_URL`과 같은 사이트여야 하며, 출처를 `CORS_ALLOWED_ORIGINS`에 지정합니다([준비 사항](../start/screens.md#준비-사항)) |
| 요청 | `Accept: application/json`을 지정하고 쿠키를 포함합니다(`fetch`의 `credentials: "include"`). 본문은 JSON으로 보냅니다 |
| 플로우 | 주소에 `flow`가 있으면 그 플로우를 읽고, 없거나 읽을 수 없으면 새로 만듭니다 |
| `csrf_token` | 플로우의 `ui.nodes`에 있는 값을 제출 본문에 넣습니다. 응답마다 값이 바뀌므로 다음 제출에는 응답의 값을 사용합니다 |
| 메시지 | 플로우의 `ui.messages`와 각 node의 `messages`를 표시합니다. 문구는 영어이므로 메시지의 `id`로 표시할 문구를 정합니다([메시지와 오류](#메시지와-오류)) |
| 이동 | auth가 응답으로 준 주소(`redirect_browser_to`, `redirect_to`)로만 브라우저를 보냅니다 |
| `login_challenge` | 로그인 화면이 받은 값을 다른 화면으로 이동할 때 주소에 함께 넘기고, 로그인 화면으로 돌아올 때 다시 사용합니다. 회원 가입이나 계정 복구를 마친 사용자가 처음의 인가 요청으로 이어집니다 |

```js
{% include "../../examples/screens/auth.js" start="// docs:call:start" end="// docs:call:end" %}
```

```js
{% include "../../examples/screens/auth.js" start="// docs:flow:start" end="// docs:flow:end" %}
```

다음 응답은 어느 화면의 제출에서나 올 수 있습니다.

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| 422 `browser_location_change_required` | 다른 주소로 이동해야 함 | `redirect_browser_to`로 이동합니다 |
| 200, 400(본문에 `ui`가 있음) | 플로우의 다음 상태 또는 입력 값 오류 | 메시지를 표시하고 응답의 플로우로 계속합니다 |
| 410 `self_service_flow_expired` | 플로우 만료 | 플로우를 새로 만들고 다시 입력하게 합니다 |
| 429 | 요청 제한 초과 | `Retry-After` 헤더의 시간(초)이 지난 뒤 다시 시도하도록 안내합니다 |
| 400, 403(본문에 `error.id`가 있음) | policy 서비스나 Kratos의 거부 | `error.id`에 따라 안내합니다([메시지와 오류](#메시지와-오류)) |
| 5xx, 연결 실패 | auth에 연결할 수 없음 | 잠시 뒤 다시 시도하도록 안내합니다 |

```js
{% include "../../examples/screens/auth.js" start="// docs:settle:start" end="// docs:settle:end" %}
```

## 로그인 화면

| 항목 | 내용 |
| --- | --- |
| 설정 | `KRATOS_LOGIN_UI_URL` |
| 주소에 붙는 값 | `login_challenge`(Hydra가 보냄) |
| 플로우 생성 | `GET /identity/self-service/login/browser?refresh=true&login_challenge=<값>` |
| 제출 | `POST <ui.action>` `{"method":"password","identifier":"<이메일>","password":"<비밀번호>","csrf_token":"<값>"}` |
| 화면에 둘 것 | 이메일과 비밀번호 입력, 회원 가입 화면과 계정 복구 화면으로 가는 링크(`login_challenge`를 넘김) |

`refresh=true`를 지정해야 브라우저에 세션 쿠키가 남아 있어도 플로우가 만들어집니다([기존 세션](#기존-세션)).

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| 422 `browser_location_change_required` | 로그인 성공 | `redirect_browser_to`로 이동합니다. Hydra가 인가 요청을 이어 갑니다 |
| 400(플로우 본문) | 이메일 또는 비밀번호가 맞지 않음 | 메시지를 표시합니다 |
| 403 `session_verified_address_required` | 이메일 인증 전 계정 | 응답의 `error.details.continue_with`에서 `action`이 `show_verification_ui`인 항목의 `flow.id`로 이메일 인증 화면을 엽니다. Kratos가 인증 코드를 다시 보냅니다 |
| 200(본문에 `session`이 있음) | `login_challenge` 없이 연 화면의 로그인 성공 | 이어 갈 인가 요청이 없으므로 로그인했다는 안내만 표시합니다 |

브라우저에 다른 계정의 세션이 남아 있으면 첫 로그인은 422로 응답하지만 Hydra가 브라우저를 새 `login_challenge`와 함께 로그인 화면으로 다시 보냅니다. 화면은 같은 순서로 한 번 더 로그인을 받습니다.

## 회원 가입 화면

| 항목 | 내용 |
| --- | --- |
| 설정 | `KRATOS_REGISTRATION_UI_URL` |
| 주소에 붙는 값 | 로그인 화면이 넘긴 `login_challenge` |
| 플로우 생성 | `GET /identity/self-service/registration/browser` |
| 제출 | `POST <ui.action>` `{"method":"password","traits":{"email":"<이메일>"},"password":"<비밀번호>","csrf_token":"<값>"}` |
| 화면에 둘 것 | 이메일과 비밀번호 입력, 로그인 화면으로 가는 링크 |

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| 플로우 생성 400 `session_already_available` | 브라우저에 세션이 있음 | [로그아웃](#로그아웃)한 뒤 플로우를 다시 만듭니다 |
| 제출 200 | 계정 생성. 로그인되지는 않습니다 | `continue_with`에서 `action`이 `show_verification_ui`인 항목을 찾아 그 `flow.id`로 이메일 인증 화면을 엽니다. 이 항목이 배열의 첫 번째가 아닐 수 있습니다 |
| 제출 400(플로우 본문) | 이미 가입한 이메일, 쓸 수 없는 비밀번호 | 메시지를 표시합니다 |
| 제출 400 `invalid_identifier` | 이메일에 ASCII가 아닌 문자가 있음 | 이메일을 다시 입력하게 합니다 |

## 이메일 인증 화면

| 항목 | 내용 |
| --- | --- |
| 설정 | `KRATOS_VERIFICATION_UI_URL` |
| 주소에 붙는 값 | `flow`(회원 가입 화면이나 로그인 화면이 넘김), `login_challenge` |
| 플로우 생성 | `GET /identity/self-service/verification/browser`(주소에 `flow`가 없을 때) |
| 제출 | 코드 요청 `{"method":"code","email":"<이메일>","csrf_token":"<값>"}`, 코드 확인 `{"method":"code","code":"<코드>","csrf_token":"<값>"}` |
| 화면에 둘 것 | 플로우의 `state`에 맞는 입력, 코드를 다시 받는 버튼, 로그인 화면으로 가는 링크(`login_challenge`를 넘김) |

| 플로우의 `state` | 화면 |
| --- | --- |
| `choose_method` | 이메일을 입력받아 코드를 요청합니다 |
| `sent_email` | 코드를 입력받아 확인합니다. 회원 가입 직후와 이메일 인증 전 로그인에서는 이 상태로 열립니다 |
| `passed_challenge` | 인증을 마쳤다고 안내하고 로그인 화면으로 가게 합니다 |

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| 200(`ui.messages`에 오류) | 코드가 맞지 않음 | 메시지를 표시합니다. 상태 코드는 200입니다 |
| 200(`state`가 `passed_challenge`) | 인증 완료 | 완료 안내와 로그인 화면 링크를 표시합니다 |
| 404 | 이메일 인증 전 로그인에서 연 플로우에 올바른 코드를 제출함 | 인증은 완료된 상태입니다. `GET /identity/self-service/verification/flows?id=<flow id>`로 플로우를 다시 읽어 `state`를 확인합니다 |
| 400 `address_not_accepted` | 인증을 요청할 수 없는 주소 | 다른 주소를 입력하게 합니다 |

코드를 다시 받으려면 플로우의 `ui.nodes`에서 `email`의 값을 읽어 코드 요청을 다시 제출합니다.

## 계정 복구 화면

| 항목 | 내용 |
| --- | --- |
| 설정 | `KRATOS_RECOVERY_UI_URL` |
| 주소에 붙는 값 | 로그인 화면이 넘긴 `login_challenge` |
| 플로우 생성 | `GET /identity/self-service/recovery/browser` |
| 제출 | 코드 요청 `{"method":"code","email":"<이메일>","csrf_token":"<값>"}`, 코드 확인 `{"method":"code","code":"<코드>","csrf_token":"<값>"}` |
| 화면에 둘 것 | 플로우의 `state`(`choose_method`, `sent_email`)에 맞는 입력, 코드를 다시 받는 버튼, 로그인 화면으로 가는 링크 |

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| 플로우 생성 400 `session_already_available` | 브라우저에 세션이 있음 | [로그아웃](#로그아웃)한 뒤 플로우를 다시 만듭니다 |
| 200(`state`가 `sent_email`) | 코드를 보냄 | 코드를 입력받습니다. 가입하지 않은 주소에도 같은 응답이 옵니다 |
| 200(`ui.messages`에 오류) | 코드가 맞지 않음 | 메시지를 표시합니다. 상태 코드는 200입니다 |
| 200(`continue_with`에 `show_settings_ui`) | 복구 완료. 복구 세션이 만들어졌습니다 | 그 항목의 `flow.id`로 설정 변경 화면을 엽니다 |
| 400 `address_not_accepted` | 복구를 요청할 수 없는 주소 | 다른 주소를 입력하게 합니다 |

## 설정 변경 화면

| 항목 | 내용 |
| --- | --- |
| 설정 | `KRATOS_SETTINGS_UI_URL` |
| 주소에 붙는 값 | `flow`(계정 복구 화면이 넘김), `login_challenge` |
| 플로우 생성 | `GET /identity/self-service/settings/browser`(주소에 `flow`가 없을 때) |
| 제출 | `POST <ui.action>` `{"method":"password","password":"<새 비밀번호>","csrf_token":"<값>"}` |
| 화면에 둘 것 | 새 비밀번호 입력, 로그인 화면과 계정 복구 화면으로 가는 링크 |

비밀번호는 계정 복구로 만든 세션에서만 바꿀 수 있습니다([비밀번호 변경](../flow/login.md#비밀번호-변경)).

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| 플로우 생성 401 `session_inactive` | 세션이 없음 | 계정 복구 화면으로 가게 합니다 |
| 제출 200(`state`가 `success`) | 비밀번호 변경 완료 | 완료 안내와 로그인 화면 링크를 표시합니다 |
| 제출 400(플로우 본문) | 쓸 수 없는 비밀번호 | 메시지를 표시합니다 |
| 제출 403 `settings_require_email_recovery` | 계정 복구로 만든 세션이 아님 | 계정 복구 화면으로 가게 합니다 |

## 오류 화면

| 항목 | 내용 |
| --- | --- |
| 설정 | `KRATOS_ERROR_UI_URL` |
| 주소에 붙는 값 | `id`(Kratos가 보냄) |
| 요청 | `GET /identity/self-service/errors?id=<값>` |
| 화면에 둘 것 | 처음부터 다시 시도하라는 안내, 오류 id, 로그인 화면으로 가는 링크 |

| 응답 | 내용 |
| --- | --- |
| 200 | `id`와 `error`(`code`, `message`, `reason`). `message`와 `reason`은 영어입니다 |
| 404 | 오류를 찾을 수 없음 |

## 승인 화면

| 항목 | 내용 |
| --- | --- |
| 설정 | `CONSENT_UI_URL` |
| 주소에 붙는 값 | `consent_challenge`(승인 서비스가 보냄) |
| 요청 | `GET /consent/request?consent_challenge=<값>`, `POST /consent` `{"consent_challenge":"<값>","accept":true}` |
| 화면에 둘 것 | 클라이언트의 이름, 허용하면 클라이언트가 받는 것, 허용과 거부 버튼 |

두 요청 모두 로그인 화면에서 만든 Kratos 세션 쿠키가 필요합니다. `csrf_token`은 사용하지 않습니다.

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| `GET /consent/request` 200 | 승인 요청의 내용 | `client_name`(없으면 `client_id`)과 `requested_scope`를 표시합니다 |
| `POST /consent` 200 | 결정이 전달됨 | `redirect_to`로 이동합니다 |
| 403 `consent_forbidden` | 세션이 없거나 승인 요청의 사용자와 다른 계정 | 클라이언트에서 로그인을 다시 시작하게 합니다 |
| `invalid_consent_challenge` | 승인 요청이 없거나 만료됨 | 클라이언트에서 로그인을 다시 시작하게 합니다 |

```js
{% include "../../examples/screens/consent.js" start="// docs:consent:start" end="// docs:consent:end" %}
```

클라이언트는 요청한 scope와 관계없이 토큰에서 계정의 이메일 주소와 이름을 받습니다([토큰 클레임](../features/clients.md#토큰-클레임)). 화면은 이것과 scope별 설명을 함께 표시하고, 설명을 정하지 않은 scope는 이름을 그대로 표시합니다.

## 메시지와 오류

Kratos가 플로우에 담는 메시지입니다. 화면은 `id`로 표시할 문구를 정하고, 정하지 않은 `id`는 Kratos의 문구를 표시합니다.

| `id` | 의미 | 오는 화면 |
| --- | --- | --- |
| 1010003 | 다시 로그인해야 함 | 로그인 |
| 1060001 | 본인 확인 완료. 새 비밀번호를 입력할 수 있음 | 설정 변경 |
| 1060003 | 복구 코드를 보냄 | 계정 복구 |
| 1080002 | 이메일 인증 완료 | 이메일 인증 |
| 1080003 | 인증 코드를 보냄 | 이메일 인증 |
| 4000002 | 필요한 값이 비어 있음 | 모든 화면 |
| 4000005, 4000031, 4000032, 4000033, 4000034 | 쓸 수 없는 비밀번호(너무 짧음, 너무 김, 이메일과 비슷함, 유출된 적이 있음 등) | 회원 가입, 설정 변경 |
| 4000006 | 이메일 또는 비밀번호가 맞지 않음 | 로그인 |
| 4000007 | 이미 가입한 이메일 | 회원 가입 |
| 4060006 | 복구 코드가 맞지 않거나 이미 사용함 | 계정 복구 |
| 4070006 | 인증 코드가 맞지 않거나 이미 사용함 | 이메일 인증 |

```js
{% include "../../examples/screens/auth.js" start="// docs:messages:start" end="// docs:messages:end" %}
```

플로우 본문이 아닌 응답은 `error.id`로 구분합니다.

| `error.id` | 보내는 곳 | 의미 |
| --- | --- | --- |
| `invalid_identifier` | policy 서비스 | 이메일에 ASCII가 아닌 문자가 있음 |
| `address_not_accepted` | policy 서비스 | 인증이나 복구를 요청할 수 없는 주소 |
| `settings_require_email_recovery` | policy 서비스 | 계정 복구로 만든 세션이 아닌 세션의 비밀번호 변경 |
| `invalid_method`, `undefined_field`, `invalid_field_type`, `invalid_request_body` | policy 서비스 | 본문의 형식이 맞지 않음. 사용자의 입력으로는 발생하지 않으므로 화면의 요청 코드를 확인합니다([제출 본문](../reference/submit-bodies.md#거부-조건)) |
| `session_already_available` | Kratos | 브라우저에 세션이 있음 |
| `session_inactive` | Kratos | 세션이 없음 |
| `security_csrf_violation` | Kratos | `csrf_token`이 맞지 않음. 화면을 새로 고치게 합니다 |
| `consent_forbidden`, `invalid_consent_challenge` | 승인 서비스 | [승인 화면](#승인-화면) |

```js
{% include "../../examples/screens/auth.js" start="// docs:errors:start" end="// docs:errors:end" %}
```

## 게스트 로그인

게스트는 로그인 제출의 값만 다릅니다.

1. 페이지가 애플리케이션 서버에 게스트 계정을 요청해 handle과 비밀번호를 받습니다.
2. Turnstile 위젯에서 토큰을 받습니다.
3. 로그인 플로우를 만들고, 제출 요청에 `X-Turnstile-Token` 헤더를 추가합니다.

```js
const response = await fetch(flow.ui.action, {
  method: "POST",
  headers: { Accept: "application/json", "Content-Type": "application/json", "X-Turnstile-Token": turnstileToken },
  credentials: "include",
  body: JSON.stringify({ method: "password", identifier: handle, password, csrf_token: csrfToken }),
});
```

| 응답 | 의미 |
| --- | --- |
| 422 `browser_location_change_required` | 로그인 성공. 회원과 같습니다 |
| 403 `guest_verification_failed` | Turnstile 토큰이 없거나 검증에 실패했습니다. 한 번 사용한 토큰은 다시 사용할 수 없으므로 새 토큰을 받아 제출합니다 |
| 503 `guest_verification_unavailable` | Turnstile에 연결할 수 없습니다 |

게스트의 이름 변경(설정 플로우의 `method=profile`)에도 `X-Turnstile-Token`이 필요합니다.

## 기존 세션

브라우저에 Kratos 세션 쿠키가 남아 있을 때 플로우 생성 요청의 응답은 `refresh` 매개변수에 따라 다릅니다.

| 플로우 생성 요청 | 응답 |
| --- | --- |
| `?login_challenge=<값>` | 400(`session_already_available`). 플로우가 만들어지지 않습니다 |
| `?refresh=true&login_challenge=<값>` | 200. 사용자가 다시 로그인하면 422로 인가 요청이 이어집니다 |

위 예시처럼 `refresh=true`를 지정하면 세션 쿠키가 있든 없든 같은 순서로 처리됩니다. 회원 가입 플로우는 세션 쿠키가 있으면 400(`session_already_available`)으로 응답하므로, 먼저 [로그아웃](#로그아웃)해야 합니다.

## 로그아웃

```js
const { logout_url } = await fetch(`${auth}/identity/self-service/logout/browser`, {
  headers: { Accept: "application/json" },
  credentials: "include",
}).then((r) => r.json());
await fetch(logout_url, { headers: { Accept: "application/json" }, credentials: "include" });
```

두 번째 요청이 204로 응답하면 세션이 종료된 것입니다.
