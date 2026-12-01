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

## 로그아웃

브라우저의 Kratos 세션을 종료합니다. 회원 가입과 계정 복구는 세션이 남아 있으면 플로우가 만들어지지 않으므로, 두 화면은 로그아웃을 제공해야 합니다.

| 순서 | 요청 | 응답 |
| --- | --- | --- |
| 1 | `GET /identity/self-service/logout/browser` | 200. 본문의 `logout_url` |
| 2 | `GET <logout_url>` | 204. 세션이 종료됩니다 |
