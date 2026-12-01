# 로그인 화면

로그인, 회원 가입, 이메일 인증, 계정 복구, 설정 변경, 오류, 승인 화면은 운영자가 만들어 제공하는 웹 페이지입니다. auth는 화면을 제공하지 않으며, Kratos와 Hydra가 브라우저를 운영자의 화면 주소로 보냅니다. 저장소의 `examples/screens/`에 그대로 복사해 고칠 수 있는 예시 화면이 있습니다.

## 화면 배치

### 화면을 두는 곳

화면은 정적 파일을 제공할 수 있는 웹 서버나 애플리케이션에 둡니다. 다음 조건을 충족해야 합니다.

| 조건 | 내용 |
| --- | --- |
| 주소 | https 주소 |
| 사이트 | `AUTH_PUBLIC_URL`과 같은 사이트(등록 도메인이 같은 주소). 예를 들어 auth가 `auth.example.com`이면 화면은 `app.example.com` |
| CORS | 화면의 출처를 `CORS_ALLOWED_ORIGINS`에 지정합니다. 같은 사이트라도 호스트나 포트가 다르면 출처가 다릅니다 |

Kratos의 세션 쿠키는 `Secure`, `HttpOnly`, `SameSite=Lax`이고 auth 호스트에 설정되므로, 사이트가 다른 화면은 쿠키를 주고받을 수 없습니다.

### 화면과 설정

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

### 예시 화면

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

### 배포

예시 화면을 `https://app.example.com/auth/`에, auth를 `https://auth.example.com`에 둔 경우의 순서입니다.

1. `examples/screens/`의 HTML, JavaScript, CSS 파일을 웹 서버가 제공하는 디렉터리에 복사합니다. `try/` 디렉터리는 복사하지 않습니다.

    ```bash
    cp examples/screens/*.html examples/screens/*.js examples/screens/*.css /var/www/app/auth/
    ```

2. `config.js`의 `AUTH_URL`과 일곱 HTML 파일의 `connect-src`를 auth의 주소로 바꿉니다. 주소 끝에 슬래시를 붙이지 않습니다.

    ```bash
    cd /var/www/app/auth
    sed -i 's|http://localhost:8080|https://auth.example.com|' config.js *.html
    ```

3. auth의 `.env`에 화면의 주소와 출처를 지정합니다.

    ```bash
    KRATOS_LOGIN_UI_URL=https://app.example.com/auth/login.html
    KRATOS_REGISTRATION_UI_URL=https://app.example.com/auth/registration.html
    KRATOS_VERIFICATION_UI_URL=https://app.example.com/auth/verification.html
    KRATOS_RECOVERY_UI_URL=https://app.example.com/auth/recovery.html
    KRATOS_SETTINGS_UI_URL=https://app.example.com/auth/settings.html
    KRATOS_ERROR_UI_URL=https://app.example.com/auth/error.html
    CONSENT_UI_URL=https://app.example.com/auth/consent.html
    CORS_ALLOWED_ORIGINS=https://app.example.com
    ```

4. 설정을 적용합니다.

    ```bash
    docker compose -f "$DEPLOY/compose.yaml" up -d
    ```

5. 인가 요청이 로그인 화면으로 이어지는지 확인합니다. [등록한 클라이언트](../features/clients.md#클라이언트-등록)의 값으로 요청하면 `Location`이 로그인 화면 주소이고 `login_challenge`가 붙어 있어야 합니다.

    ```bash
    curl -sI "https://auth.example.com/oauth2/auth?client_id=<client_id>&response_type=code&scope=openid&redirect_uri=<redirect_uri>&state=check-0123456789&code_challenge=<code_challenge>&code_challenge_method=S256" | grep -i '^location'
    ```

6. 브라우저에서 클라이언트의 로그인을 시작해 로그인 화면에서 로그인한 뒤 `redirect_uri`로 `code`가 돌아오는지 확인합니다.

### 로컬에서 실행

예시 화면을 실제 Kratos, Hydra와 함께 실행해 인가 요청부터 토큰 발급까지 확인할 수 있습니다. 저장소 루트에서 실행합니다.

```bash
docker compose -f examples/screens/try/compose.yaml up -d --wait
```

| 주소 | 내용 |
| --- | --- |
| `http://localhost:8088/` | 예시 화면 |
| `http://localhost:8080` | auth(`AUTH_PUBLIC_URL`) |
| `http://localhost:8025` | Kratos가 보낸 메일(인증 코드, 복구 코드) |

클라이언트를 등록하고 인가 요청을 시작합니다.

```bash
docker compose -f examples/screens/try/compose.yaml exec hydra hydra create client -e http://127.0.0.1:4445 \
  --name "외부 클라이언트" --grant-type authorization_code,refresh_token --response-type code \
  --scope openid,offline_access --redirect-uri http://127.0.0.1:4446/callback \
  --token-endpoint-auth-method client_secret_basic --format json

docker compose -f examples/screens/try/compose.yaml exec hydra hydra perform authorization-code \
  -e http://localhost:8080 --client-id <client_id> --client-secret <client_secret> \
  --scope openid,offline_access --no-open
```

브라우저에서 `http://127.0.0.1:4446/`을 열어 "Authorize application"을 누르면 로그인 화면으로 이동합니다. 회원 가입 링크로 계정을 만들고, 메일의 인증 코드를 입력한 뒤 로그인하면 승인 화면을 거쳐 토큰이 표시됩니다.

```bash
docker compose -f examples/screens/try/compose.yaml down --volumes
```

!!! warning "시험용 구성"
    이 구성은 Hydra를 개발 모드(`--dev`)로 실행하고 Kratos와 Hydra의 데이터를 메모리에 저장합니다. 운영에는 사용하지 마세요.

## 요청

화면은 Kratos의 브라우저 플로우를 JSON으로 호출합니다. 모든 요청에 `Accept: application/json`을 지정하고 쿠키를 포함합니다.

```js
{% include "../../examples/screens/auth.js" start="// docs:call:start" end="// docs:call:end" %}
```

화면이 열리면 주소의 `flow`로 플로우를 읽고, 없으면 새로 만듭니다. 제출할 때는 플로우의 `csrf_token`을 함께 보내며, 응답마다 `csrf_token`이 바뀌므로 다음 제출에는 응답의 값을 사용합니다.

```js
{% include "../../examples/screens/auth.js" start="// docs:flow:start" end="// docs:flow:end" %}
```

## 로그인

로그인 화면은 주소의 `login_challenge`로 플로우를 만듭니다. `refresh=true`를 함께 지정해 브라우저에 세션 쿠키가 남아 있어도 플로우가 만들어지게 합니다.

```
GET /identity/self-service/login/browser?refresh=true&login_challenge=<값>
POST <ui.action>  {"method":"password","identifier":"<이메일>","password":"<비밀번호>","csrf_token":"<값>"}
```

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| 422 `browser_location_change_required` | 로그인 성공 | `redirect_browser_to`로 이동합니다 |
| 400(플로우 본문) | 입력 값 오류(비밀번호 불일치 등) | 응답의 `ui.messages`와 각 node의 `messages`를 표시합니다 |
| 403 `session_verified_address_required` | 이메일 인증 전 | 응답의 `error.details.continue_with`에서 `action`이 `show_verification_ui`인 항목의 `flow.id`로 인증 화면을 엽니다. Kratos가 인증 코드를 다시 보냅니다 |
| 410 `self_service_flow_expired` | 플로우 만료 | 플로우를 새로 만들어 다시 제출하게 합니다 |
| 429 | 요청 제한 초과 | `Retry-After` 헤더의 시간(초)이 지난 뒤 다시 시도하도록 안내합니다 |
| 400, 403(`error.id`가 있는 본문) | policy 서비스의 거부 | [오류 응답](../reference/responses.md)의 `error.id`에 따라 안내합니다 |

```js
{% include "../../examples/screens/auth.js" start="// docs:settle:start" end="// docs:settle:end" %}
```

- 이메일 인증 전 로그인에서 연 인증 플로우에 올바른 코드를 제출하면 Kratos가 404로 응답합니다. 인증은 완료된 상태이므로, 화면은 플로우를 다시 읽어 `state`가 `passed_challenge`인지 확인한 뒤 로그인으로 돌아갑니다.
- 브라우저에 다른 계정의 세션이 남아 있으면 첫 로그인은 422로 응답하지만 Hydra가 브라우저를 새 `login_challenge`와 함께 로그인 화면으로 다시 보냅니다. 한 번 더 로그인하면 새 계정으로 인가 요청이 이어집니다.

400 `invalid_method`, `undefined_field`, `invalid_field_type`, `invalid_request_body`는 본문의 형식이 맞지 않을 때의 응답이며 응답의 `reason`에 해당 필드 이름이 들어 있습니다([제출 본문](../reference/submit-bodies.md#거부-조건)). 사용자의 입력으로는 발생하지 않으므로 화면의 요청 코드를 확인하세요.

## 메시지 표시

Kratos는 입력 오류와 안내를 플로우의 `ui.messages`와 각 node의 `messages`에 담습니다. 문구는 영어이므로, 화면은 메시지의 `id`로 표시할 문구를 정합니다.

```js
{% include "../../examples/screens/auth.js" start="// docs:messages:start" end="// docs:messages:end" %}
```

policy 서비스와 승인 서비스의 거부, 요청 제한은 `error.id`와 상태 코드로 구분합니다.

```js
{% include "../../examples/screens/auth.js" start="// docs:errors:start" end="// docs:errors:end" %}
```

## 회원 가입, 이메일 인증, 계정 복구

같은 방식으로 플로우를 만들고 `ui.action`에 제출합니다. `method`마다 보낼 수 있는 필드는 [제출 본문](../reference/submit-bodies.md#경로별-method와-필드)에 있습니다.

| 플로우 | 생성 주소 | 제출 본문 |
| --- | --- | --- |
| 회원 가입 | `/identity/self-service/registration/browser` | `method=password`, `traits.email`, `password`, `csrf_token` |
| 이메일 인증 | `/identity/self-service/verification/browser` | `method=code`, `email` 또는 `code`, `csrf_token` |
| 계정 복구 | `/identity/self-service/recovery/browser` | `method=code`, `email` 또는 `code`, `csrf_token` |
| 설정 변경 | `/identity/self-service/settings/browser` | `method=password`, `password`, `csrf_token` |

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| 회원 가입 200 | 계정 생성. 로그인되지 않습니다 | `continue_with`에서 `action`이 `show_verification_ui`인 항목을 찾아 그 `flow.id`로 인증 화면을 엽니다. 브라우저 플로우에서는 이 항목이 첫 번째가 아닙니다 |
| 이메일 인증, 계정 복구 200(`ui.messages`에 오류) | 코드가 틀림 | 메시지를 표시합니다. 상태 코드는 200입니다 |
| 이메일 인증 200(`state`가 `passed_challenge`) | 인증 완료 | 로그인 화면으로 돌아갑니다 |
| 계정 복구 200(`continue_with`에 `show_settings_ui`) | 복구 완료 | 그 `flow.id`로 설정 변경 화면을 엽니다 |
| 회원 가입, 계정 복구의 플로우 생성 400 `session_already_available` | 브라우저에 세션이 있음 | [로그아웃](#로그아웃)한 뒤 다시 만듭니다 |
| 설정 변경의 플로우 생성 401 `session_inactive` | 세션이 없음 | 계정 복구부터 다시 진행합니다 |
| 설정 변경 403 `settings_require_email_recovery` | 계정 복구로 만든 세션이 아님 | 계정 복구부터 다시 진행합니다([비밀번호 변경](../flow/login.md#비밀번호-변경)) |

- 회원 가입이나 계정 복구를 마친 사용자를 인가 요청으로 돌려보내려면, 로그인 화면이 처음 받은 `login_challenge`를 다른 화면으로 이동할 때 주소에 함께 넘겼다가 로그인 플로우를 만들 때 사용합니다.

## 승인 화면

승인 화면은 주소의 `consent_challenge`로 승인 요청의 내용을 읽어 보여 주고, 사용자의 결정을 제출합니다([승인 화면](../features/consent.md#승인-화면)).

```js
{% include "../../examples/screens/consent.js" start="// docs:consent:start" end="// docs:consent:end" %}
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
