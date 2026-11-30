# 로그인

auth는 두 가지 로그인 경로를 제공합니다. 앱은 Kratos(`/identity/`)에서 세션 토큰을 받고, 외부 클라이언트(MCP 클라이언트 등)는 Hydra(그 외 경로)의 OAuth 2.0 인가 코드 흐름으로 액세스 토큰을 받습니다.

```mermaid
flowchart LR
    app[앱] -- "API 플로우" --> kratos["Kratos<br/>/identity/"]
    kratos -- "세션 토큰, API 토큰" --> app
    app -- "API 토큰" --> server[애플리케이션 서버]
    ext["외부 클라이언트<br/>(MCP 등)"] -- "인가 코드, PKCE" --> hydra["Hydra<br/>/oauth2/"]
    hydra -- "액세스 토큰" --> ext
    ext -- "액세스 토큰" --> resource[리소스 서버]
    hydra -. "로그인·동의 요청" .-> ui[로그인·동의 화면]
    ui -. "로그인" .-> kratos
```

| 경로 | 클라이언트 | 받는 토큰 | 토큰 발급자 |
| --- | --- | --- | --- |
| [앱 로그인](#앱-로그인) | 직접 만든 앱 | 세션 토큰, API 토큰(JWT) | Kratos(서명 키는 Hydra가 보관) |
| [외부 클라이언트 로그인](#외부-클라이언트-로그인) | 등록된 OAuth 2.0 클라이언트 | 액세스 토큰(JWT, RS256) | Hydra |

## 앱 로그인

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
- 비밀번호를 변경하거나 계정 복구를 완료하면 그 계정의 다른 세션이 모두 만료됩니다.

[설치](../start/install.md#5-동작-확인)의 동작 확인 명령이 이 순서를 그대로 실행합니다.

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
    U->>H: 동의 수락(관리 API, scope, 토큰 클레임)
    H-->>B: redirect_uri로 이동(code)
    B->>C: code
    C->>H: POST /oauth2/token<br/>code, code_verifier
    H-->>C: 액세스 토큰
```

액세스 토큰은 JWT입니다. 리소스 서버는 issuer의 discovery 문서(`/.well-known/openid-configuration`)가 가리키는 JWKS로 서명을 확인하며, Hydra를 호출할 필요가 없습니다. JWT는 만료 전에 취소할 수 없으므로 유효 시간은 Hydra의 `ttl.access_token`(기본 1시간)으로 정합니다.

!!! warning "로그인·동의 화면 미포함"
    `deploy/`에는 로그인·동의 화면이 없으므로, 이 상태로는 외부 클라이언트 로그인을 사용할 수 없습니다. 사용하려면 다음이 필요합니다.

    - 로그인·동의 화면을 만들어 실행합니다.
    - 화면 주소를 `deploy/hydra/hydra.yml`의 `urls.login`, `urls.consent`에 지정합니다.
    - 로그인 수락과 동의 수락은 Hydra 관리 API(`127.0.0.1:4445`)로 요청합니다. 이 주소는 auth의 네트워크 네임스페이스 안에서만 열려 있고 Envoy도 전달하지 않으므로([관리 API](../features/admin-api.md)), 화면의 서버 부분은 그 네임스페이스 안에서 실행해야 합니다.
