# 공통 요구 사항

모든 화면에 적용되는 요구 사항입니다.

## 화면의 주소

| 항목 | 요구 사항 |
| --- | --- |
| 주소 | https 주소 |
| 사이트 | `AUTH_PUBLIC_URL`과 같은 사이트(등록 도메인이 같은 주소) |
| 출처 | `CORS_ALLOWED_ORIGINS`에 지정 |

Kratos의 세션 쿠키는 `Secure`, `HttpOnly`, `SameSite=Lax`이고 auth 호스트에 설정되므로, 사이트가 다른 화면은 쿠키를 주고받을 수 없습니다.

## 요청

| 항목 | 요구 사항 |
| --- | --- |
| 헤더 | `Accept: application/json` |
| 쿠키 | 요청에 포함(`fetch`의 `credentials: "include"`) |
| 본문 | JSON |

```js
{% include "../../../examples/screens/auth.js" start="// docs:call:start" end="// docs:call:end" %}
```

## 플로우

| 항목 | 요구 사항 |
| --- | --- |
| 읽기 | 주소에 `flow`가 있으면 `GET /identity/self-service/<플로우>/flows?id=<값>`으로 읽습니다 |
| 생성 | 주소에 `flow`가 없거나 읽을 수 없으면 `GET /identity/self-service/<플로우>/browser`로 새로 만듭니다 |
| 제출 | 플로우의 `ui.action`에 POST합니다 |
| `csrf_token` | 플로우의 `ui.nodes`에 있는 값을 제출 본문에 넣습니다. 응답마다 값이 바뀌므로 다음 제출에는 응답의 값을 사용합니다 |

```js
{% include "../../../examples/screens/auth.js" start="// docs:flow:start" end="// docs:flow:end" %}
```

## 응답 처리

다음 응답은 어느 화면의 제출에서나 올 수 있습니다.

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| 422 `browser_location_change_required` | 다른 주소로 이동해야 함 | `redirect_browser_to`로 이동합니다 |
| 200, 400(본문에 `ui`가 있음) | 플로우의 다음 상태 또는 입력 값 오류 | 메시지를 표시하고 응답의 플로우로 계속합니다 |
| 410 `self_service_flow_expired` | 플로우 만료 | 플로우를 새로 만들고 다시 입력하게 합니다 |
| 429 | 요청 제한 초과 | `Retry-After` 헤더의 시간(초)이 지난 뒤 다시 시도하도록 안내합니다 |
| 400, 403(본문에 `error.id`가 있음) | policy 서비스나 Kratos의 거부 | `error.id`에 따라 안내합니다([메시지와 오류](messages.md)) |
| 5xx, 연결 실패 | auth에 연결할 수 없음 | 잠시 뒤 다시 시도하도록 안내합니다 |

```js
{% include "../../../examples/screens/auth.js" start="// docs:settle:start" end="// docs:settle:end" %}
```

## 메시지 표시

플로우의 `ui.messages`와 각 node의 `messages`를 표시합니다. Kratos의 문구는 영어이므로 메시지의 `id`로 표시할 문구를 정합니다([메시지와 오류](messages.md)).

## 화면 사이의 이동

| 항목 | 요구 사항 |
| --- | --- |
| 이동할 주소 | auth가 응답으로 준 주소(`redirect_browser_to`, `redirect_to`)로만 브라우저를 보냅니다 |
| `login_challenge` | 로그인 화면이 받은 값을 다른 화면으로 이동할 때 주소에 함께 넘기고, 로그인 화면으로 돌아올 때 다시 사용합니다 |

## 보안

!!! warning "이동할 주소"
    브라우저는 auth가 응답 본문으로 준 주소(`redirect_browser_to`, `redirect_to`, `logout_url`)로만 보냅니다. 화면의 주소에 붙은 값으로 이동할 곳을 정하지 않으며, `http`, `https` 이외의 주소는 따르지 않습니다.

!!! warning "응답의 값 표시"
    auth가 준 문자열(메시지의 문구, 오류의 `reason`, 클라이언트 이름, scope)은 텍스트로 표시합니다. HTML로 해석되는 방법(`innerHTML` 등)으로 넣지 않습니다.

!!! warning "비밀번호와 코드"
    비밀번호, 인증 코드, 복구 코드는 제출 본문에만 넣습니다. 주소, 브라우저 저장소(`localStorage`, `sessionStorage`), 로그, 분석 도구로 보내지 않습니다. 화면 사이에 주소로 넘기는 값은 `flow`와 `login_challenge`뿐입니다.

!!! warning "화면에 넣는 스크립트"
    화면의 스크립트는 화면과 같은 출처에서만 불러옵니다. 다른 출처의 스크립트(분석, 광고, 위젯)는 입력한 비밀번호를 읽을 수 있으므로 넣지 않습니다. [게스트 로그인](login.md#게스트-로그인)의 Turnstile 위젯처럼 필요한 경우에는 그 출처만 허용합니다.

!!! warning "Content-Security-Policy"
    화면마다 `Content-Security-Policy`를 지정합니다. 요청할 수 있는 곳(`connect-src`)은 auth의 주소 하나로 제한하고, 인라인 스크립트를 허용하지 않습니다. 예시 화면은 다음 값을 사용합니다.

    ```
    default-src 'none'; script-src 'self'; style-src 'self'; connect-src <AUTH_PUBLIC_URL>; base-uri 'none'; form-action 'none'
    ```

!!! warning "프레임"
    화면이 다른 사이트의 프레임 안에 표시되지 않게 합니다. 웹 서버가 화면의 응답에 `Content-Security-Policy: frame-ancestors 'none'` 또는 `X-Frame-Options: DENY` 헤더를 붙입니다. 이 지시문은 HTML의 `<meta>`로는 적용되지 않습니다.

!!! warning "CORS_ALLOWED_ORIGINS"
    `CORS_ALLOWED_ORIGINS`에는 화면의 출처만 지정합니다. 지정한 출처의 페이지는 사용자의 세션 쿠키를 포함해 auth에 요청할 수 있습니다.

??? note "세션 쿠키"
    Kratos의 세션 쿠키는 `HttpOnly`라서 화면의 스크립트가 읽을 수 없습니다. 화면은 쿠키를 다루지 않고 요청에 포함시키기만 합니다. 세션 토큰(`X-Session-Token`)을 받는 API 플로우는 브라우저 화면에서 사용하지 않습니다.

??? note "csrf_token"
    `csrf_token`은 Kratos가 플로우마다 발급하고 `csrf_token_<해시>` 쿠키와 짝을 맞춰 확인합니다. 값이 맞지 않으면 `security_csrf_violation`으로 거부됩니다. 화면은 값을 저장해 두지 않고 응답에서 매번 읽습니다.

??? note "요청 제한"
    제출 요청에는 클라이언트 주소별, 식별자별 [요청 제한](../../features/rate-limits.md)이 적용됩니다. 화면에서 따로 횟수를 세지 않으며, 429 응답을 받으면 `Retry-After`만큼 기다리도록 안내합니다.

## 로그아웃

브라우저의 Kratos 세션을 종료합니다. 회원 가입과 계정 복구는 세션이 남아 있으면 플로우가 만들어지지 않으므로, 두 화면은 로그아웃을 제공해야 합니다.

| 순서 | 요청 | 응답 |
| --- | --- | --- |
| 1 | `GET /identity/self-service/logout/browser` | 200. 본문의 `logout_url` |
| 2 | `GET <logout_url>` | 204. 세션이 종료됩니다 |

## 참조

Ory 문서는 최신판만 제공되며 Ory Network를 기준으로 쓰여 있습니다. 이 문서와 다른 부분은 이 문서를 따릅니다.

| 자료 | 다루는 내용 | 기준 |
| --- | --- | --- |
| [Custom UI basic integration](https://www.ory.com/docs/kratos/bring-your-own-ui/custom-ui-basic-integration) | 플로우의 생성, 조회, 제출, `csrf_token` | Ory 문서 최신판 |
| [Custom UI advanced integration](https://www.ory.com/docs/kratos/bring-your-own-ui/custom-ui-advanced-integration) | `refresh=true`, 422 응답의 처리 | Ory 문서 최신판 |
| [UI 구성 요소](https://www.ory.com/docs/kratos/concepts/ui-user-interface) | `ui.nodes`와 메시지의 구조 | Ory 문서 최신판 |
| [Kratos API 명세](https://github.com/ory/kratos/blob/v26.2.0/spec/api.json) | 요청과 응답의 형식, `continue_with`의 종류 | Kratos v26.2.0 |
| [RFC 9700](https://www.rfc-editor.org/rfc/rfc9700) §4.16, §4.11.2 | 프레임 방지, 이동할 주소의 검증 | 2025-01 |
| [OWASP ASVS 5.0.0](https://github.com/OWASP/ASVS/tree/v5.0.0_release/5.0/en) V3.4.3, V3.4.6, V3.7.2 | `Content-Security-Policy`, `frame-ancestors`, 이동할 주소 | 5.0.0 |
| [CSP Level 3](https://www.w3.org/TR/CSP3/) §3.3 | `<meta>`로 지정할 수 없는 지시문 | W3C 초안 |
| [NIST SP 800-63B-4](https://pages.nist.gov/800-63-4/sp800-63b.html) §3.1.1.2 | 비밀번호 입력(붙여넣기, 비밀번호 관리자 허용) | 800-63B-4 |
| [WCAG 2.2](https://www.w3.org/TR/WCAG22/) 3.3.8, 1.3.5 | 인증 화면의 접근성, 입력 목적 표시 | 2.2 |
| [autocomplete 속성](https://developer.mozilla.org/en-US/docs/Web/HTML/Reference/Attributes/autocomplete) | `username`, `current-password`, `new-password`, `one-time-code` | MDN |
