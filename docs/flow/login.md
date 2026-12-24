# 로그인

모든 클라이언트는 OAuth 2.0 인가 코드 Flow(PKCE)로 로그인합니다. 직접 만든 앱의 회원과 게스트, 외부 클라이언트(MCP 클라이언트 등)가 같은 순서를 따르며, 토큰은 Hydra가 발급합니다. 사용자 확인은 로그인 화면이 Kratos로 처리합니다.

```mermaid
flowchart LR
    client["클라이언트<br/>(앱, 외부 클라이언트)"] -- "1. 인가 요청" --> hydra["Hydra<br/>/oauth2/"]
    hydra -- "2. 로그인" --> ui[로그인 화면]
    ui -- "3. 브라우저 플로우" --> kratos["Kratos<br/>/identity/"]
    hydra -- "4. 인가" --> consent["인가 서비스<br/>/consent"]
    client -- "5. 토큰" --> server[애플리케이션 서버]
```

| 구성 요소 | 위치 | 역할 |
| --- | --- | --- |
| Hydra | auth(`/oauth2/` 등) | 인가 요청을 받고 토큰을 발급합니다 |
| 로그인 화면 | 운영자가 만드는 웹 페이지(`KRATOS_LOGIN_UI_URL`) | 사용자를 Kratos로 로그인시킵니다 |
| Kratos | auth(`/identity/`) | 계정과 세션을 관리하고, 로그인 결과를 Hydra에 알립니다 |
| 인가 서비스 | auth(`/consent`) | 클라이언트에 줄 권한을 확정하고 토큰에 넣을 클레임을 정합니다 |

## 인가 코드 Flow

로그인까지의 순서입니다.

```mermaid
sequenceDiagram
    participant B as 브라우저
    participant H as Hydra
    participant U as 로그인 화면
    participant K as Kratos
    Note over B: 클라이언트가<br/>인가 요청 주소를 엽니다
    B->>H: GET /oauth2/auth
    H-->>B: 302 로그인 화면<br/>(login_challenge)
    B->>U: 로그인 화면 열기
    U->>K: 브라우저 플로우 생성<br/>(login_challenge)
    K-->>U: ui.action, csrf_token
    U->>K: 로그인 제출
    K->>H: 로그인 수락
    K-->>U: 422 redirect_browser_to
    U->>B: 그 주소로 이동
```

인가와 토큰 발급의 순서입니다.

```mermaid
sequenceDiagram
    participant C as 클라이언트
    participant B as 브라우저
    participant H as Hydra
    participant S as 인가 서비스
    B->>H: GET /oauth2/auth<br/>(login_verifier)
    H-->>B: 302 /consent<br/>(consent_challenge)
    B->>S: GET /consent
    S->>H: 인가 요청 수락<br/>(scope, audience, 클레임)
    S-->>B: 303 Hydra
    B->>H: GET /oauth2/auth<br/>(consent_verifier)
    H-->>B: 303 redirect_uri (code, iss)
    B->>C: code
    C->>H: POST /oauth2/token<br/>(code, code_verifier)
    H-->>C: 액세스 토큰, ID 토큰,<br/>리프레시 토큰
```

1. 클라이언트가 브라우저로 Hydra의 인가 요청 주소를 엽니다. 네이티브 앱은 앱 안 브라우저 탭이나 시스템 브라우저를 사용합니다.
2. Hydra가 브라우저를 로그인 화면으로 보냅니다. 주소에 `login_challenge`가 붙습니다.
3. 로그인 화면이 `login_challenge`로 Kratos의 브라우저 플로우를 만들고 로그인을 제출합니다([로그인 화면의 요청](#로그인-화면의-요청)).
4. Kratos가 Hydra에 로그인 수락을 보내고, 로그인 화면에는 다음에 이동할 주소(`redirect_browser_to`)를 422로 응답합니다.
5. Hydra가 브라우저를 인가 서비스로 보냅니다. 인가 서비스는 클라이언트 설정에 따라 바로 수락하거나 인가 화면으로 보냅니다([인가](../features/consent.md)).
6. Hydra가 브라우저를 클라이언트의 `redirect_uri`로 보냅니다. 주소에 `code`와 `iss`가 붙습니다.
7. 클라이언트가 `code`와 `code_verifier`를 토큰 엔드포인트에 보내 토큰을 받습니다([클라이언트와 토큰](../features/clients.md)).

브라우저 플로우의 제출 요청에는 [검사 순서](checks.md)의 검사가 적용됩니다. 로그인한 계정과 세션은 Kratos의 로그에 남습니다([로그인과 회원 가입](../reference/logs.md#로그인과-회원-가입)).

## 로그인 화면의 요청

로그인 화면은 Kratos의 브라우저 플로우를 JSON으로 호출합니다. 요청에는 `Accept: application/json`을 지정하고 쿠키를 포함해야 합니다(`fetch`의 `credentials: 'include'`).

| 순서 | 요청 | 응답 |
| --- | --- | --- |
| 1 | `GET /identity/self-service/login/browser?login_challenge=<값>` | 200. 플로우의 `ui.action`이 제출 주소이고, `ui.nodes`에 `csrf_token`이 있습니다. `csrf_token_<해시>` 쿠키가 설정됩니다 |
| 2 | `POST <ui.action>` (JSON `method`, `identifier`, `password`, `csrf_token`) | 422(`browser_location_change_required`). 본문의 `redirect_browser_to`로 이동합니다. `ory_kratos_session` 쿠키가 설정됩니다 |

!!! note "422 응답"
    `login_challenge`로 만든 플로우에서 로그인에 성공하면 Kratos는 200이 아니라 422로 응답합니다. 본문의 `error.id`가 `browser_location_change_required`이면 로그인 화면은 `redirect_browser_to`로 브라우저를 이동시켜야 합니다.

!!! warning "로그인 화면의 출처"
    Kratos의 쿠키는 `Secure`, `HttpOnly`, `SameSite=Lax`이고 auth 호스트에만 설정됩니다. 로그인 화면이 이 쿠키를 주고받으려면 다음 조건을 충족해야 합니다.

    - `AUTH_PUBLIC_URL`이 https여야 합니다.
    - 로그인 화면의 출처가 `AUTH_PUBLIC_URL`과 같은 사이트(등록 도메인이 같은 주소. 예를 들어 `app.example.com`과 `auth.example.com`)여야 합니다.
    - 출처가 다르다면 그 출처를 `CORS_ALLOWED_ORIGINS`에 지정해야 합니다([교차 출처 요청](../features/proxy.md#교차-출처-요청cors)).

회원 가입, 이메일 인증, 계정 복구, 설정 변경도 같은 방식으로 호출합니다. 플로우 생성 주소는 `/identity/self-service/<플로우>/browser`이고, 제출 주소는 플로우의 `ui.action`입니다.

- 회원 가입 직후에는 로그인되지 않습니다. Kratos가 인증 코드를 메일로 보내고, 그 코드를 제출해야 이메일 인증이 완료됩니다.
- 인증하지 않은 계정의 비밀번호 로그인은 403(`session_verified_address_required`)으로 거부되며, 이때 Kratos가 인증 코드를 다시 보냅니다.
- 세션 쿠키가 있는 브라우저에서는 플로우 생성 주소에 `refresh=true`를 지정해야 로그인 플로우가 만들어집니다([기존 세션](../integrate/screens/login.md#기존-세션)).

### 비밀번호 변경

비밀번호는 계정 복구로 만든 세션에서만 변경할 수 있습니다. 비밀번호 로그인으로 만든 세션의 변경 요청은 policy 서비스가 403(`settings_require_email_recovery`)으로 거부합니다.

```mermaid
sequenceDiagram
    participant U as 로그인 화면
    participant K as Kratos(/identity/)
    participant M as 메일
    U->>K: GET /identity/self-service/recovery/browser
    K-->>U: 플로우(ui.action, csrf_token)
    U->>K: POST ui.action<br/>method=code, email, csrf_token
    K->>M: 복구 코드
    U->>K: POST ui.action<br/>method=code, code, csrf_token
    K-->>U: 200 continue_with(show_settings_ui), 세션 쿠키
    U->>K: POST 설정 플로우의 ui.action<br/>method=password, password, csrf_token
    K-->>U: 200 state=success
```

- 복구 코드를 제출하면 그 계정의 기존 세션이 모두 만료되고, 새 세션 쿠키와 설정 플로우 id를 받습니다.
- 비밀번호를 변경하면 변경에 사용한 세션을 제외한 다른 세션이 모두 만료됩니다.

## 게스트 로그인

게스트는 이메일 없이 만드는 임시 계정입니다. 게스트도 위의 인가 코드 Flow를 그대로 따르며, 로그인 화면이 제출하는 자격 증명만 다릅니다. `GUEST_ENABLED`를 설정했을 때만 동작합니다([게스트](../features/guest.md)).

| | 회원 | 게스트 |
| --- | --- | --- |
| 계정 생성 | 로그인 화면의 회원 가입 | 애플리케이션 서버가 [관리 API](../features/admin-api.md)로 생성 |
| 로그인 제출의 자격 증명 | 사용자가 입력한 이메일과 비밀번호 | 애플리케이션 서버가 생성한 handle과 비밀번호 |
| 로그인 제출의 추가 헤더 | 없음 | `X-Turnstile-Token` |
| 토큰의 `schema_id` | 회원 schema의 id | `KRATOS_GUEST_SCHEMA_ID` |

```mermaid
sequenceDiagram
    participant U as 로그인 화면
    participant A as 애플리케이션 서버
    participant K as auth(/identity/)
    participant T as Turnstile
    U->>A: 게스트 계정 요청
    A->>K: POST /identity/admin/identities<br/>schema_id=guest, handle, password
    K-->>A: 201 identity id
    A-->>U: handle, password
    U->>K: POST ui.action<br/>X-Turnstile-Token, method=password, identifier=handle, password, csrf_token
    K->>T: 토큰 검증
    T-->>K: 성공
    K->>A: 애플리케이션 훅(/login)
    A-->>K: 허용
    K-->>U: 422 redirect_browser_to
```

- 로그인 화면이 애플리케이션 서버에서 handle과 비밀번호를 받는 방법은 애플리케이션이 정합니다.
- Turnstile 토큰이 없거나 검증에 실패하면 로그인 제출은 Kratos로 전달되지 않고 403(`verification_failed`)으로 거부됩니다. 세션은 생성되지 않습니다.
- 애플리케이션 훅은 `KRATOS_HOOK_URL`을 설정했을 때만 호출되며, 애플리케이션이 거부하면 로그인이 처리되지 않습니다.
- 게스트의 이름 변경 요청에도 Turnstile 토큰이 필요합니다. handle은 변경할 수 없습니다.
- 422 응답 이후의 순서와 받는 토큰의 형식은 회원과 같습니다. 애플리케이션 서버는 토큰의 `schema_id`로 회원과 게스트를 구분합니다.

## URL client_id 클라이언트의 로그인

`client_id`가 `https://` 주소인 클라이언트는 Hydra에 등록하지 않고 로그인합니다. 위의 인가 코드 Flow를 그대로 따르며, auth가 인가 요청을 Hydra에 넘기기 전에 그 주소의 문서로 클라이언트를 확인합니다. `CLIENT_ID_METADATA_ENABLED`를 설정했을 때만 동작합니다([URL client_id](../features/client-id-metadata.md)).

| | 등록한 클라이언트 | URL `client_id` 클라이언트 |
| --- | --- | --- |
| Hydra의 클라이언트 | 운영자가 등록 | auth가 `client_id` 주소의 문서를 확인해 생성 |
| 인가 요청의 `resource` | 선택 | 필수 |
| 요청할 수 있는 scope | 등록한 scope | 읽기, 쓰기, 선택 scope, `offline_access`, `offline`, `openid` |
| 사용자 | 회원과 게스트 | 2단계 인증을 거친 회원 |
| 인가 화면 | 등록 옵션과 이전 허용에 따라 생략 | 언제나 표시 |
| 토큰의 계정 클레임 | `email`, `email_verified`, `name`, `schema_id` | `schema_id` |

인가 요청에서 로그인 화면까지의 순서입니다.

```mermaid
sequenceDiagram
    participant B as 브라우저
    participant P as policy 서비스
    participant D as client_id 주소
    participant H as Hydra
    B->>P: GET /oauth2/auth<br/>(client_id, redirect_uri, resource)
    P->>D: GET client_id<br/>(Envoy와 Smokescreen을 거침)
    D-->>P: 클라이언트 정보 문서
    Note over P: 문서와 redirect_uri 확인
    P->>H: 클라이언트 생성 또는 수정<br/>(관리 API)
    P->>H: 인가 요청 전달
    H-->>B: 302 로그인 화면<br/>(login_challenge)
```

로그인 뒤 인가 화면에서 토큰까지의 순서입니다.

```mermaid
sequenceDiagram
    participant C as 클라이언트
    participant B as 브라우저
    participant H as Hydra
    participant S as 인가 서비스
    participant A as 인가 화면
    participant K as Kratos
    H-->>B: 302 /consent<br/>(consent_challenge)
    B->>S: GET /consent
    S-->>B: 303 인가 화면
    A->>S: GET /consent/request
    opt 2단계 인증을 거치지 않은 세션
        S-->>A: 403 second_factor_required
        A->>K: 2단계 인증 로그인
        K-->>A: 인가 화면으로 복귀
        A->>S: GET /consent/request
    end
    S-->>A: 클라이언트 정보와 요청한 권한
    A->>S: POST /consent<br/>(accept, write, opt_in)
    S->>H: 인가 요청 수락<br/>(scope, audience)
    S-->>A: redirect_to
    B->>H: GET /oauth2/auth<br/>(consent_verifier)
    H-->>B: 303 redirect_uri (code, iss)
    B->>C: code
    C->>H: POST /oauth2/token<br/>(code, code_verifier)
    H-->>C: 액세스 토큰, 리프레시 토큰
```

- 받은 문서는 기억해 두고 다시 씁니다. 기억한 문서가 있는 인가 요청은 문서를 받지 않습니다([문서를 다시 받는 시점](../features/client-id-metadata.md#문서를-다시-받는-시점)).
- 문서를 확인하지 못한 인가 요청은 Hydra로 전달되지 않습니다. auth가 `redirect_uri`로 보내지 않고 400이나 503으로 응답합니다([확인하지 못한 인가 요청](../features/client-id-metadata.md#확인하지-못한-인가-요청)).
- `resource`가 없거나 목록에 없는 인가 요청은 인가 화면 없이 `invalid_target`으로 거부됩니다([resource](../features/client-id-metadata.md#resource)).
- 게스트의 세션이면 인가 요청이 `access_denied`로 거부됩니다. 2단계 인증을 등록하지 않은 회원은 인가 화면이 등록 화면으로 보냅니다([2단계 인증](../features/second-factor.md#url-client_id-클라이언트의-인가)).
- 쓰기 scope와 선택 scope는 사용자가 인가 화면에서 그 권한을 켰을 때만 토큰에 들어갑니다([요청할 수 있는 scope](../features/client-id-metadata.md#요청할-수-있는-scope)).
- 토큰 요청도 policy 서비스를 거쳐 Hydra로 전달됩니다.

## API 플로우

Kratos의 API 플로우(`/identity/self-service/<플로우>/api`)도 호출할 수 있습니다. 다만 API 플로우의 로그인은 Hydra에 전달되지 않으므로, 세션 토큰만 받고 인가 코드 Flow는 이어지지 않습니다. [설치](../start/install.md#5-동작-확인)의 동작 확인 명령은 API 플로우를 사용합니다.
