# 로그인

로그인 경로는 세 가지입니다. 회원과 게스트는 앱에서 Kratos(`/identity/`)의 API 플로우로 로그인하고, 외부 클라이언트(MCP 클라이언트 등)는 Hydra(그 외 경로)의 OAuth 2.0 인가 코드 흐름을 사용합니다. 어느 경로든 애플리케이션 서버에 제출하는 토큰은 issuer가 같은 JWT입니다.

```mermaid
flowchart LR
    app["앱<br/>(회원, 게스트)"] -- "1. 로그인(API 플로우)" --> kratos["Kratos<br/>/identity/"]
    ext["외부 클라이언트<br/>(MCP 등)"] -- "1. 로그인(인가 코드)" --> hydra["Hydra<br/>/oauth2/"]
    app -- "2. API 토큰" --> server[애플리케이션 서버]
    ext -- "2. 액세스 토큰" --> server
```

| 경로 | 클라이언트 | 로그인 방법 | 서버에 제출하는 토큰 |
| --- | --- | --- | --- |
| [회원 로그인](#회원-로그인) | 앱 | 이메일과 비밀번호 | API 토큰(JWT, ES256) |
| [게스트 로그인](#게스트-로그인) | 앱 | 애플리케이션 서버가 만든 게스트 계정의 handle과 비밀번호, Turnstile 토큰 | API 토큰(JWT, ES256) |
| [외부 클라이언트 로그인](#외부-클라이언트-로그인) | 등록된 OAuth 2.0 클라이언트 | Hydra의 인가 코드 흐름 | 액세스 토큰(JWT, RS256) |

## 토큰 검증

API 토큰과 액세스 토큰은 `iss`가 같고(`AUTH_PUBLIC_URL` 뒤에 `/`를 붙인 값), 서명 키도 같은 JWKS에 게시됩니다. 애플리케이션 서버는 issuer 하나만 설정하면 discovery 문서(`/.well-known/openid-configuration`)가 가리키는 JWKS로 두 토큰을 모두 검증할 수 있습니다. 키는 토큰 헤더의 `kid`로 선택합니다.

| 클레임 | API 토큰 | 액세스 토큰 |
| --- | --- | --- |
| `iss` | `AUTH_PUBLIC_URL` 뒤에 `/`를 붙인 값 | 같은 값 |
| `sub` | 계정의 identity id | 로그인 화면이 로그인 수락에 지정한 `subject` |
| `aud` | `API_TOKEN_AUDIENCE`(문자열) | 클라이언트가 토큰 요청에 지정한 `audience`의 배열. 지정하지 않으면 빈 배열 |
| `schema_id`, `email`, `email_verified`, `name` | 계정 정보([API 토큰](../features/api-token.md)) | 동의 화면이 동의 수락의 `session.access_token`에 지정한 값 |

두 토큰은 `aud`로 구분합니다. 액세스 토큰의 `aud`에 값을 넣으려면 Hydra에 등록한 클라이언트의 `audience` 목록에 그 값이 있어야 합니다.

## 회원 로그인

앱은 Kratos의 API 플로우를 사용하고, 로그인하면 세션 토큰을 받습니다. 쿠키는 사용하지 않습니다. 아래 요청은 모두 Envoy를 거치며, 제출 요청에는 [검사 순서](checks.md)의 검사가 적용됩니다.

### 회원 가입과 이메일 인증

회원 가입 직후에는 세션 토큰이 발급되지 않습니다. Kratos가 인증 코드를 메일로 보내고, 앱이 그 코드를 제출해야 이메일 인증이 완료됩니다.

```mermaid
sequenceDiagram
    participant A as 앱
    participant K as auth(/identity/)
    participant M as 메일
    A->>K: GET /identity/self-service/registration/api
    K-->>A: 플로우 id
    A->>K: POST /identity/self-service/registration?flow=(플로우 id)<br/>method=password, traits.email, password
    K-->>A: 200, continue_with[0].action=show_verification_ui, 인증 플로우 id
    K->>M: 인증 코드
    A->>K: POST /identity/self-service/verification?flow=(인증 플로우 id)<br/>method=code, code
    K-->>A: 200, state=passed_challenge
```

### 로그인과 API 토큰

```mermaid
sequenceDiagram
    participant A as 앱
    participant K as auth(/identity/)
    participant S as 애플리케이션 서버
    A->>K: GET /identity/self-service/login/api
    K-->>A: 플로우 id
    A->>K: POST /identity/self-service/login?flow=(플로우 id)<br/>method=password, identifier, password
    K-->>A: 200, session_token
    A->>K: GET /identity/sessions/whoami?tokenize_as=api<br/>X-Session-Token
    K-->>A: tokenized(JWT)
    A->>S: Authorization: Bearer JWT
    S->>S: issuer의 JWKS로 서명 확인
```

- 인증하지 않은 계정의 비밀번호 로그인은 403(`session_verified_address_required`)으로 거부되며, 이때 Kratos가 인증 코드를 다시 보냅니다.
- 로그인에 성공하면 policy 서비스가 [접근 기록](../reference/logs.md#접근-기록)을 남깁니다.
- API 토큰 교환은 `API_TOKEN_AUDIENCE`를 설정했을 때만 동작합니다. 클레임과 검증 방법은 [API 토큰](../features/api-token.md)을 참고하세요.

[설치](../start/install.md#5-동작-확인)의 동작 확인 명령이 이 순서를 그대로 실행합니다.

### 비밀번호 변경

비밀번호는 계정 복구로 만든 세션에서만 변경할 수 있습니다. 비밀번호 로그인으로 만든 세션의 변경 요청은 policy 서비스가 403(`settings_require_email_recovery`)으로 거부합니다.

```mermaid
sequenceDiagram
    participant A as 앱
    participant K as auth(/identity/)
    participant M as 메일
    A->>K: GET /identity/self-service/recovery/api
    K-->>A: 플로우 id
    A->>K: POST /identity/self-service/recovery?flow=(플로우 id)<br/>method=code, email
    K->>M: 복구 코드
    A->>K: POST /identity/self-service/recovery?flow=(플로우 id)<br/>method=code, code
    K-->>A: continue_with(set_ory_session_token, show_settings_ui)
    A->>K: POST /identity/self-service/settings?flow=(설정 플로우 id)<br/>X-Session-Token, method=password, password
    K-->>A: 200, state=success
```

- 복구 코드를 제출하면 그 계정의 기존 세션이 모두 만료되고, 응답의 `continue_with`에 새 세션 토큰과 설정 플로우 id가 들어 있습니다.
- 비밀번호를 변경하면 변경에 사용한 세션을 제외한 다른 세션이 모두 만료됩니다.

## 게스트 로그인

게스트는 이메일 없이 만드는 임시 계정입니다. 계정은 애플리케이션 서버가 [관리 API](../features/admin-api.md)로 만들고, 앱은 그 계정의 handle과 비밀번호로 로그인합니다. `GUEST_ENABLED`를 설정했을 때만 동작합니다([게스트](../features/guest.md)).

```mermaid
sequenceDiagram
    participant A as 앱
    participant S as 애플리케이션 서버
    participant K as auth(/identity/)
    participant T as Turnstile
    A->>S: 게스트 계정 요청
    S->>K: POST /identity/admin/identities<br/>schema_id=guest, handle, password
    K-->>S: 201, identity id
    S-->>A: handle, password
    A->>K: GET /identity/self-service/login/api
    K-->>A: 플로우 id
    A->>K: POST /identity/self-service/login?flow=(플로우 id)<br/>X-Turnstile-Token, method=password, identifier=handle, password
    K->>T: 토큰 검증
    T-->>K: 성공
    K->>S: 애플리케이션 훅(/login)
    S-->>K: 허용
    K-->>A: 200, session_token
    A->>K: GET /identity/sessions/whoami?tokenize_as=api<br/>X-Session-Token
    K-->>A: tokenized(JWT, schema_id=guest)
```

- 애플리케이션 서버가 앱에 handle과 비밀번호를 전달하는 방법은 애플리케이션이 정합니다.
- Turnstile 토큰이 없거나 검증에 실패하면 로그인 요청은 Kratos로 전달되지 않고 403(`guest_verification_failed`)으로 거부됩니다.
- 애플리케이션 훅은 `KRATOS_HOOK_URL`을 설정했을 때만 호출되며, 애플리케이션이 거부하면 로그인이 처리되지 않습니다.
- 게스트의 이름 변경 요청에도 Turnstile 토큰이 필요합니다. handle은 변경할 수 없습니다.
- 게스트의 API 토큰은 `schema_id`가 `KRATOS_GUEST_SCHEMA_ID`이고 `email`이 없습니다. 애플리케이션 서버는 이 값으로 회원과 게스트를 구분합니다.

## 외부 클라이언트 로그인

외부 클라이언트는 Hydra에 OAuth 2.0 클라이언트로 등록한 뒤 인가 코드 흐름을 사용합니다. 토큰은 Hydra가 발급하지만, Hydra에는 사용자 계정과 로그인 화면이 없습니다. 사용자 계정과 비밀번호는 Kratos에 있습니다. 그래서 두 서비스 사이에 로그인·동의 화면이 필요합니다.

1. Hydra가 인가 요청을 받으면 브라우저를 로그인 화면으로 보냅니다.
2. 로그인 화면이 Kratos로 사용자를 로그인시키고, 그 사용자의 identity id를 Hydra에 알립니다(로그인 수락).
3. 동의 화면이 클라이언트에 줄 권한(scope)을 사용자에게 확인받고 Hydra에 알립니다(동의 수락).
4. Hydra가 클라이언트에 인가 코드를 주고, 클라이언트는 이 코드로 액세스 토큰을 받습니다.

브라우저가 Kratos(`/identity/`)를 호출하는 것은 2단계, 즉 로그인 화면이 사용자를 확인하는 단계뿐입니다. 그 외의 요청은 모두 Hydra로 갑니다.

```mermaid
sequenceDiagram
    participant C as 외부 클라이언트
    participant B as 브라우저
    participant H as Hydra(/oauth2/)
    participant U as 로그인·동의 화면
    participant K as Kratos(/identity/)
    C->>B: 인가 요청 주소 열기
    B->>H: GET /oauth2/auth<br/>client_id, redirect_uri, code_challenge
    H-->>B: 로그인 화면으로 이동(login_challenge)
    B->>U: 로그인 화면
    U->>K: 로그인, 세션 확인
    U->>H: 로그인 수락(관리 API, subject=identity id)
    H-->>B: 동의 화면으로 이동(consent_challenge)
    B->>U: 동의 화면
    U->>H: 동의 수락(관리 API, scope, session.access_token)
    H-->>B: redirect_uri로 이동(code)
    B->>C: code
    C->>H: POST /oauth2/token<br/>code, code_verifier
    H-->>C: 액세스 토큰
```

액세스 토큰은 JWT이므로 애플리케이션 서버는 Hydra를 호출하지 않고 [토큰 검증](#토큰-검증)의 방법으로 확인합니다. JWT는 만료 전에 취소할 수 없으므로 유효 시간은 Hydra의 `ttl.access_token`(기본 1시간)으로 정합니다.

동의 화면이 동의 수락의 `session.access_token`에 지정한 값 가운데 `schema_id`, `email`, `email_verified`, `name`은 액세스 토큰의 최상위 클레임이 됩니다(`deploy/hydra/hydra.yml`의 `oauth2.allowed_top_level_claims`). 그 밖의 이름은 `ext` 아래에만 들어갑니다. 애플리케이션 서버가 API 토큰과 같은 방법으로 사용자를 확인하려면, 동의 화면이 로그인한 계정의 이 네 값을 API 토큰과 같은 값으로 지정해야 합니다.

!!! warning "로그인·동의 화면 미포함"
    `deploy/`에는 로그인·동의 화면이 없으므로, 이 상태로는 외부 클라이언트 로그인을 사용할 수 없습니다. 사용하려면 다음이 필요합니다.

    - 로그인·동의 화면을 만들어 실행합니다.
    - 화면 주소를 `deploy/hydra/hydra.yml`의 `urls.login`, `urls.consent`에 지정합니다.
    - 로그인 수락과 동의 수락은 Hydra 관리 API(`127.0.0.1:4445`)로 요청합니다. 이 주소는 auth의 네트워크 네임스페이스 안에서만 열려 있고 Envoy도 전달하지 않으므로([관리 API](../features/admin-api.md)), 화면의 서버 부분은 그 네임스페이스 안에서 실행해야 합니다.
