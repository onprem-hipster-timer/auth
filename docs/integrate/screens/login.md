# 로그인 화면

<img src="../../../assets/screens/login.png" alt="이메일과 비밀번호 입력란, 로그인하기 버튼, 회원 가입과 비밀번호 찾기 링크가 있는 로그인 화면" class="screen"> <img src="../../../assets/screens/login-error.png" alt="이메일 또는 비밀번호가 맞지 않습니다라는 안내가 표시된 로그인 화면" class="screen">

## 목적

사용자의 이메일과 비밀번호를 받아 Kratos에 로그인시키고, Hydra의 인가 요청으로 브라우저를 돌려보냅니다.

## 진입

| 진입 경로 | 주소에 붙는 값 |
| --- | --- |
| Hydra가 인가 요청에서 보냄 | `login_challenge` |
| 다른 화면의 로그인 링크 | `login_challenge`(그 화면이 넘김) |

## 화면 요소

| 요소 | 요구 사항 |
| --- | --- |
| 이메일 입력 | `autocomplete="username"` |
| 비밀번호 입력 | `autocomplete="current-password"` |
| 로그인 버튼 | 플로우의 `ui.action`에 제출 |
| 회원 가입 링크 | [회원 가입 화면](registration.md)으로 이동. `login_challenge`를 넘김 |
| 계정 복구 링크 | [계정 복구 화면](recovery.md)으로 이동. `login_challenge`를 넘김 |
| 알림 영역 | 플로우의 메시지와 오류를 표시 |

## 처리 순서

1. 주소의 `login_challenge`로 로그인 플로우를 만듭니다. `refresh=true`를 함께 지정합니다.
2. 플로우의 메시지를 표시합니다.
3. 사용자가 입력한 이메일과 비밀번호를 제출합니다.
4. 응답에 따라 이동하거나 메시지를 표시합니다.

## 인터페이스

| 용도 | 요청 |
| --- | --- |
| 플로우 생성 | `GET /identity/self-service/login/browser?refresh=true&login_challenge=<값>` |
| 제출 | `POST <ui.action>` `{"method":"password","identifier":"<이메일>","password":"<비밀번호>","csrf_token":"<값>"}` |

## 응답 처리

모든 화면에 공통인 응답은 [공통 요구 사항](common.md#응답-처리)을 따릅니다.

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| 422 `browser_location_change_required` | 로그인 성공 | `redirect_browser_to`로 이동합니다. Hydra가 인가 요청을 이어 갑니다 |
| 422 `browser_location_change_required`(`redirect_browser_to`에 `aal=aal2`) | 2단계 인증을 등록한 회원의 1단계 인증 성공 | [2단계 로그인](second-factor.md#2단계-로그인)을 받습니다 |
| 400(플로우 본문) | 이메일 또는 비밀번호가 맞지 않음 | 메시지를 표시합니다 |
| 403 `session_verified_address_required` | 이메일 인증 전 계정 | 응답의 `error.details.continue_with`에서 `action`이 `show_verification_ui`인 항목의 `flow.id`를 읽습니다. Kratos가 인증 코드를 다시 보냅니다 |
| 200(본문에 `session`이 있음) | `login_challenge` 없이 연 화면의 로그인 성공 | 이어 갈 인가 요청이 없으므로 로그인했다는 안내만 표시합니다 |

## 화면 전환

| 조건 | 이동 |
| --- | --- |
| 로그인 성공 | `redirect_browser_to`(Hydra). 인가 화면이 필요한 클라이언트이면 [인가 화면](consent.md)으로 이어집니다 |
| 이메일 인증 전 계정 | [이메일 인증 화면](verification.md). `flow`와 `login_challenge`를 넘김 |
| 회원 가입 링크 | [회원 가입 화면](registration.md) |
| 계정 복구 링크 | [계정 복구 화면](recovery.md) |

## 기존 세션

브라우저에 Kratos 세션 쿠키가 남아 있을 때 플로우 생성 요청의 응답은 `refresh` 매개변수에 따라 다릅니다.

| 플로우 생성 요청 | 응답 |
| --- | --- |
| `?login_challenge=<값>` | 400(`session_already_available`). 플로우가 만들어지지 않습니다 |
| `?refresh=true&login_challenge=<값>` | 200. 사용자가 다시 로그인하면 422로 인가 요청이 이어집니다 |

브라우저에 다른 계정의 세션이 남아 있으면 첫 로그인은 422로 응답하지만 Hydra가 브라우저를 새 `login_challenge`와 함께 로그인 화면으로 다시 보냅니다. 화면은 같은 순서로 한 번 더 로그인을 받습니다.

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
| 403 `verification_failed` | Turnstile 토큰이 없거나 검증에 실패했습니다. 한 번 사용한 토큰은 다시 사용할 수 없으므로 새 토큰을 받아 제출합니다 |
| 503 `verification_unavailable` | Turnstile에 연결할 수 없습니다 |

게스트의 이름 변경(설정 플로우의 `method=profile`)에도 `X-Turnstile-Token`이 필요합니다.

## 보안

!!! warning "실패 안내"
    이메일이 틀린 경우와 비밀번호가 틀린 경우를 구분해 안내하지 않습니다. Kratos는 두 경우에 같은 메시지(4000006)를 보냅니다.

!!! warning "login_challenge"
    `login_challenge`는 주소에서 읽어 플로우 생성 요청과 다른 화면으로의 링크에만 사용합니다. 화면에 표시하거나 저장하지 않습니다.

??? note "자동 완성"
    이메일 입력에 `autocomplete="username"`, 비밀번호 입력에 `autocomplete="current-password"`를 지정하면 비밀번호 관리자가 저장된 값을 채웁니다. 비밀번호 붙여넣기를 막지 않습니다.

??? note "로그인 시도 횟수"
    같은 이메일로 보낸 로그인 제출은 클라이언트 주소와 상관없이 함께 세어 [요청 제한](../../features/rate-limits.md)이 적용됩니다. 제한을 넘으면 그 이메일의 로그인은 횟수가 다시 채워질 때까지 429로 응답합니다.

## 참조

| 자료 | 다루는 내용 |
| --- | --- |
| [User login](https://www.ory.com/docs/kratos/self-service/flows/user-login) | 로그인 플로우 |
| [Custom UI advanced integration](https://www.ory.com/docs/kratos/bring-your-own-ui/custom-ui-advanced-integration) | `refresh=true`, 422 응답의 처리 |
| [Kratos API 명세](https://github.com/ory/kratos/blob/v26.2.0/spec/api.json) | `updateLoginFlow`의 요청과 응답 |
