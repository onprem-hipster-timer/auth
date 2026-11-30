# 로그인 화면

로그인 화면은 운영자가 만드는 웹 페이지입니다. Hydra가 인가 요청을 받으면 브라우저를 이 페이지로 보내고, 페이지는 Kratos의 브라우저 플로우로 사용자를 로그인시킵니다.

## 조건

- 주소를 `KRATOS_LOGIN_UI_URL`에 지정합니다.
- 출처가 `AUTH_PUBLIC_URL`과 같은 사이트여야 하고, 출처가 다르다면 `CORS_ALLOWED_ORIGINS`에 지정해야 합니다([로그인 화면의 출처](../flow/login.md#로그인-화면의-요청)).
- 모든 요청에 `Accept: application/json`을 지정하고 쿠키를 포함합니다.

## 로그인

페이지는 주소의 `login_challenge`를 읽어 플로우를 만들고, 사용자가 입력한 값을 제출합니다.

```js
const auth = "https://auth.example.com";
const challenge = new URLSearchParams(location.search).get("login_challenge");

const flow = await fetch(`${auth}/identity/self-service/login/browser?refresh=true&login_challenge=${encodeURIComponent(challenge)}`, {
  headers: { Accept: "application/json" },
  credentials: "include",
}).then((r) => r.json());

const csrfToken = flow.ui.nodes.find((n) => n.attributes.name === "csrf_token").attributes.value;

const response = await fetch(flow.ui.action, {
  method: "POST",
  headers: { Accept: "application/json", "Content-Type": "application/json" },
  credentials: "include",
  body: JSON.stringify({ method: "password", identifier: email, password, csrf_token: csrfToken }),
});
const body = await response.json();

if (response.status === 422 && body.error?.id === "browser_location_change_required") {
  location.href = body.redirect_browser_to;
}
```

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| 422 `browser_location_change_required` | 로그인 성공 | `redirect_browser_to`로 이동합니다 |
| 400(플로우 본문) | 입력 값 오류(비밀번호 불일치 등) | 응답의 `ui.messages`와 각 node의 `messages`를 표시합니다. 플로우 id는 그대로이고 `csrf_token`은 바뀌므로, 다시 제출할 때는 응답의 `csrf_token`을 사용합니다 |
| 403 `session_verified_address_required` | 이메일 인증 전 | 인증 코드 입력 화면으로 이동합니다. Kratos가 인증 코드를 다시 보냅니다 |
| 429 | 요청 제한 초과 | `Retry-After` 헤더의 시간(초)이 지난 뒤 다시 시도하도록 안내합니다 |
| 400, 403(`error.id`가 있는 본문) | policy 서비스의 거부 | [오류 응답](../reference/responses.md)의 `error.id`에 따라 안내합니다 |

400 `invalid_method`, `undefined_field`, `invalid_field_type`, `invalid_request_body`는 본문의 형식이 맞지 않을 때의 응답입니다. `method`가 없거나, `method`가 정의하지 않은 필드를 보냈거나, 값의 형식이 다른 경우이며 응답의 `reason`에 해당 필드 이름이 들어 있습니다([제출 본문](../reference/submit-bodies.md#거부-조건)). 사용자의 입력으로는 발생하지 않으므로 화면의 요청 코드를 확인하세요.

## 회원 가입, 이메일 인증, 계정 복구

같은 방식으로 플로우를 만들고 `ui.action`에 제출합니다. `method`마다 보낼 수 있는 필드는 [제출 본문](../reference/submit-bodies.md#경로별-method와-필드)에 있습니다.

| 플로우 | 생성 주소 | 제출 본문 |
| --- | --- | --- |
| 회원 가입 | `/identity/self-service/registration/browser` | `method=password`, `traits.email`, `password`, `csrf_token` |
| 이메일 인증 | `/identity/self-service/verification/browser` | `method=code`, `email` 또는 `code`, `csrf_token` |
| 계정 복구 | `/identity/self-service/recovery/browser` | `method=code`, `email` 또는 `code`, `csrf_token` |
| 설정 변경 | `/identity/self-service/settings/browser` | `method=password`, `password`, `csrf_token` |

- 회원 가입 직후에는 로그인되지 않습니다. 인증 코드를 제출한 뒤 로그인 플로우를 다시 진행합니다.
- 비밀번호 변경은 계정 복구로 만든 세션에서만 허용됩니다. 계정 복구 코드를 제출하면 받은 응답의 `continue_with`에 설정 플로우 id가 들어 있습니다([비밀번호 변경](../flow/login.md#비밀번호-변경)).
- 회원 가입을 마친 사용자를 인가 요청으로 돌려보내려면, 페이지가 처음 받은 `login_challenge`를 보관해 두었다가 로그인 플로우를 만들 때 사용합니다.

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
