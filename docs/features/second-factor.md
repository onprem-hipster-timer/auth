# 2단계 인증

회원은 비밀번호 같은 1단계 인증 뒤에 TOTP(인증 앱의 6자리 코드)나 복구 코드로 한 번 더 본인을 확인할 수 있습니다. 2단계 인증 방법은 TOTP와 복구 코드(Kratos의 `lookup_secret`) 두 가지입니다.

이 기능은 기본으로 꺼져 있습니다. 끄면 생성되는 설정과 동작이 이 기능이 없던 때와 같습니다.

## 켜는 방법

`.env`에 다음 두 값을 넣고 배포 디렉터리에서 `docker compose up -d`를 다시 실행합니다. Kubernetes에서는 같은 값을 `auth-env` Secret에 넣고 Pod를 다시 만듭니다.

```
SECOND_FACTOR_ENABLED=true
TURNSTILE_SECRET_KEY=<Turnstile 비밀 키>
```

`TURNSTILE_SECRET_KEY`가 없으면 policy 서비스와 `config`가 실행되지 않습니다. 2단계 인증 제출은 모두 Turnstile로 확인합니다([Turnstile](#turnstile)).

[URL client_id](client-id-metadata.md)(`CLIENT_ID_METADATA_ENABLED=true`)를 켜려면 이 기능도 켜야 합니다. 켜지 않으면 policy 서비스와 `config`가 실행되지 않습니다.

켜면 `config`가 Kratos 설정에 다음 값을 더합니다. 이 값은 `kratos.env`로 바꿀 수 없습니다([고정된 설정](../reference/ory.md#고정된-설정)).

{% include-markdown "../_generated/fixed-settings.md" start="<!-- fixed-settings:kratos-second-factor:start -->" end="<!-- fixed-settings:kratos-second-factor:end -->" %}

## 운영자가 정할 설정

인증 앱에 보이는 발급자 이름은 Kratos 설정 `selfservice.methods.totp.config.issuer`입니다. `kratos.env`에 서비스 이름을 넣습니다.

```
SELFSERVICE_METHODS_TOTP_CONFIG_ISSUER=Example
```

인증 앱에 보이는 계정 이름은 회원의 이메일 주소입니다(`deploy/kratos/identity.schema.json`). 게스트는 2단계 인증을 등록할 수 없습니다.

로그인 화면이 2단계 인증 화면이나 설정 화면에 `return_to`를 붙여 플로우를 만들려면 그 주소가 Kratos의 `selfservice.allowed_return_urls`에 있어야 합니다. `kratos.env`에 쉼표로 구분해 넣습니다. 없는 주소는 Kratos가 400 `self_service_flow_return_to_forbidden`으로 거부합니다.

```
SELFSERVICE_ALLOWED_RETURN_URLS=https://login.example.com/,https://app.example.com/
```

[URL client_id](client-id-metadata.md)를 켰다면 인가 화면 주소(`CONSENT_UI_URL`)도 이 목록에 넣습니다. 인가 화면은 2단계 인증을 마친 뒤 인가 화면으로 돌아오는 로그인 플로우를 만듭니다([URL client_id 클라이언트의 인가](#url-client_id-클라이언트의-인가)).

## 로그인 동작

2단계 인증을 등록하지 않은 회원의 로그인은 이 기능을 켜기 전과 같습니다.

2단계 인증을 등록한 회원은 로그인할 때마다 1단계 인증 뒤에 2단계 인증을 거칩니다. Kratos는 1단계 인증 제출에 422 `browser_location_change_required`로 답하고, `redirect_browser_to`는 `aal=aal2`를 붙인 로그인 플로우 주소입니다.

2단계 인증을 마치기 전의 세션으로는 `/sessions/whoami`와 설정 변경을 쓸 수 없습니다. Kratos가 403 `session_aal2_required`로 답합니다.

2단계 인증은 설정 화면에서 등록하고 해제합니다. 설정 변경은 최근에 로그인한 세션에서만 받습니다(`SELFSERVICE_FLOWS_SETTINGS_PRIVILEGED_SESSION_MAX_AGE`).

복구 코드는 12개이고 한 코드는 한 번만 쓸 수 있습니다. 설정 화면에서 새로 만들면 이전 코드는 쓸 수 없습니다.

TOTP나 복구 코드를 등록한 세션은 그 자리에서 2단계 인증을 마친 세션이 됩니다.

## URL client_id 클라이언트의 인가

[URL client_id](client-id-metadata.md) 클라이언트의 인가는 2단계 인증을 거친 회원의 세션에서만 수락합니다. 인가 서비스는 브라우저의 Kratos 세션이 다음을 모두 만족할 때만 수락합니다.

- 인가 요청의 subject와 같은 identity의 세션
- 회원 identity schema(`default`)의 계정
- TOTP나 복구 코드로 2단계 인증을 거친 세션(AAL2). [2단계 인증을 요구하지 않는 회원](#2단계-인증을-요구하지-않는-회원)의 세션에는 적용하지 않습니다

2단계 인증을 마친 시각은 보지 않습니다.

세션이 인가 요청의 subject와 다른 identity의 세션이거나 세션이 없으면 인가 요청을 `access_denied`로 거부합니다. 클라이언트는 `redirect_uri`에서 `error=access_denied`를 받습니다.

subject가 게스트(회원 identity schema `default`가 아닌 계정)이면 인가 요청을 `access_denied`로 거부합니다. 게스트는 2단계 인증을 등록할 수 없습니다.

회원인 subject의 세션이지만 2단계 인증을 거치지 않았으면 인가 요청을 거부하지 않고 인가 화면으로 보냅니다. 인가 화면이 그 세션으로 인가 요청을 읽거나 수락하면 403 `second_factor_required`로 답하고, 인가 요청은 그대로 남습니다. 거부는 2단계 인증 없이도 받습니다.

인가 화면은 2단계 인증을 받은 뒤 같은 주소로 돌아옵니다. 돌아온 세션이 2단계 인증을 거쳤으면 인가 서비스는 평소와 같이 답합니다([인가 화면](../integrate/screens/consent.md#2단계-인증-요구)).

TOTP나 복구 코드를 등록한 세션은 2단계 인증을 거친 세션입니다. 2단계 인증을 등록하지 않은 회원도 등록한 뒤 같은 세션으로 수락할 수 있습니다.

인가 화면 주소(`CONSENT_UI_URL`)가 없으면 2단계 인증이 없는 세션의 인가 요청은 `access_denied`로 거부합니다.

Kratos가 403 `session_aal2_required`로 답하는 세션은 계정을 알 수 없으므로 subject의 세션이 아닌 세션과 같습니다.

2단계 인증을 등록한 회원은 로그인할 때 Kratos가 2단계 인증을 받으므로, 인가 단계에 2단계 인증을 거친 세션으로 옵니다.

Hydra는 브라우저에 기억한 로그인이 있으면 다음 인가 요청에 그 로그인을 다시 씁니다. 새로 로그인받으려는 클라이언트는 인가 요청에 `prompt=login`이나 `max_age`를 보냅니다([인가 요청](client-id-metadata.md#인가-요청)).

소셜 로그인처럼 로그인 화면을 거치지 않는 1단계 인증도 같습니다. 2단계 인증을 등록한 회원은 Kratos가 2단계 인증 로그인으로 보내고, 등록하지 않은 회원은 인가 화면에서 `second_factor_required`를 받습니다.

다른 클라이언트의 인가는 2단계 인증과 상관없이 이전과 같습니다.

이미 발급한 리프레시 토큰은 2단계 인증 없이 갱신됩니다.

### 2단계 인증을 요구하지 않는 회원

TOTP나 복구 코드를 사용할 수 없는 회원은 `SECOND_FACTOR_EXEMPT_IDENTITIES`에 적습니다. 이 회원은 2단계 인증을 거치지 않은 세션으로도 URL `client_id` 클라이언트의 인가를 수락할 수 있습니다.

`.env`(Kubernetes에서는 `auth-env` Secret)에 회원의 Kratos identity id를 넣습니다. 여러 회원은 쉼표로 구분합니다.

```
SECOND_FACTOR_EXEMPT_IDENTITIES=0b5a8f0e-3c1d-4e7a-9f26-5d8c7b6a4e31,f81d4fae-7dec-41d0-a765-00a0c91e6bf6
```

비워 두면 모든 회원에게 2단계 인증을 요구합니다. UUID가 아닌 항목이나 빈 항목이 있으면 인가 서비스와 `config`가 실행되지 않습니다.

이 설정은 URL `client_id` 클라이언트의 인가에 필요한 2단계 인증에만 적용됩니다.

- 인가 화면은 그대로 거칩니다.
- 세션이 없거나 다른 identity의 세션이면 `access_denied`로 거부합니다.
- 게스트의 id를 적어도 게스트의 인가 요청은 `access_denied`로 거부합니다.
- 2단계 인증을 등록한 회원은 목록에 있어도 로그인할 때 2단계 인증을 거칩니다.

## 기기 분실

TOTP 기기를 잃은 회원은 복구 코드로 로그인한 뒤 설정 화면에서 TOTP를 해제하고 새 기기를 등록합니다.

메일로 받은 코드로 계정을 복구한 세션은 2단계 인증을 마치기 전의 세션입니다. 등록한 회원은 복구 뒤 TOTP나 복구 코드로 2단계 인증을 마쳐야 비밀번호를 바꿀 수 있습니다.

TOTP 기기와 복구 코드를 모두 잃은 회원은 스스로 로그인할 수 없습니다. auth의 [관리 API](admin-api.md)로는 2단계 인증만 지울 수 없고, identity 삭제와 세션 만료만 할 수 있습니다.

## Turnstile

2단계 인증 제출은 `X-Turnstile-Token` 헤더를 담아야 합니다. policy 서비스는 게스트 요청과 같은 방법으로 확인합니다([게스트](guest.md#turnstile)).

| 제출 | `method` |
| --- | --- |
| 로그인 | `totp`, `lookup_secret` |
| 설정 변경 | `totp`(등록, 해제), `lookup_secret`(만들기, 확정, 보기, 해제) |

| 응답 | 경우 |
| --- | --- |
| 403 `verification_failed` | 토큰이 없거나, 2048바이트를 넘거나, 통과하지 못했거나, 이미 받은 토큰 |
| 503 `verification_unavailable` | Turnstile에 연결할 수 없거나 응답을 해석할 수 없음 |

Turnstile 위젯의 `action`은 확인하지 않습니다.

## 설정 변경 제출

이 기능을 켜면 policy 서비스가 회원 세션의 `totp`, `lookup_secret` 설정 변경을 Kratos로 넘깁니다. 제출 본문의 필드는 [제출 본문](../reference/submit-bodies.md)에 있습니다.

게스트 세션의 2단계 인증 설정 변경과, 이 기능을 끈 때의 2단계 인증 설정 변경은 403 `settings_require_email_recovery`로 거부합니다.
