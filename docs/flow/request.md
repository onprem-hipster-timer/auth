# 요청 경로

auth는 아래 표의 컨테이너로 구성됩니다. 모든 컨테이너는 네트워크 네임스페이스 하나를 공유하고 루프백 주소로 통신합니다. 주소와 포트는 코드에 고정되어 있어 변경할 수 없습니다.

## 컨테이너

| 컨테이너 | 이미지 | 역할 |
| --- | --- | --- |
| Envoy | 공식 이미지 `envoyproxy/envoy` | 모든 요청을 받아 Kratos, Hydra, 인가 서비스로 전달합니다. Kratos로 가는 요청 중 검사가 필요한 요청은 policy 서비스의 검사를 거칩니다. Hydra의 인가 응답과 discovery 문서는 policy 서비스가 고친 뒤 반환합니다. `CLIENT_ID_METADATA_ENABLED`를 켰을 때 클라이언트 정보 문서와 `private_key_jwt` 클라이언트의 키를 Smokescreen을 거쳐 받아 옵니다. `CLIENT_ID_METADATA_RESOLVER`나 `CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER`를 설정했을 때 policy 서비스의 DNS over HTTPS 질의를 그 주소로 전달합니다 |
| policy 서비스 | 이 저장소의 `cmd/policy`를 ko로 빌드한 이미지 | Envoy의 ext_proc 호출을 받아 Kratos로 가는 요청을 검사하고, Hydra의 인가 응답과 discovery 문서를 고칩니다. `CLIENT_ID_METADATA_RESOLVER`를 설정했을 때 Smokescreen의 DNS 질의를 받아 Envoy의 DNS over HTTPS 리스너로 보냅니다 |
| 인가 서비스 | policy 서비스와 같은 이미지(`consent` 명령) | Hydra의 인가 요청을 처리합니다([인가](../features/consent.md)) |
| Kratos | `oryd/kratos` | 회원 가입, 로그인, 이메일 인증, 계정 복구, 설정 변경, 세션을 처리합니다 |
| Hydra | `oryd/hydra` | OAuth 2.0과 OpenID Connect를 처리합니다 |
| Smokescreen | `ghcr.io/stripe/smokescreen` | `CLIENT_ID_METADATA_ENABLED`를 켰을 때 Envoy가 클라이언트 정보 문서와 `private_key_jwt` 클라이언트의 키를 받는 연결을 중계합니다([URL client_id](../features/client-id-metadata.md)) |
| `hook-client` | policy 서비스와 같은 이미지(`hook-client` 명령) | `KRATOS_HOOK_URL`을 설정했을 때 Envoy 훅 리스너가 훅 요청에 넣을 토큰을 줍니다. 첫 훅 요청에서 훅 클라이언트를 Hydra에 등록하고 토큰을 받습니다([훅 요청 토큰](../features/guest.md#훅-요청-토큰)) |

이미지 버전은 [Compose 서비스](../reference/containers.md#compose-서비스)에서 확인할 수 있습니다.

```mermaid
%%{init: {"flowchart": {"curve": "monotoneX"}}}%%
flowchart LR
    client(["클라이언트"])
    subgraph ns["네트워크 네임스페이스"]
        envoy["<b>Envoy</b><br/>요청 수신과 전달<br/>요청 제한<br/>접근 로그"]
        smokescreen["<b>Smokescreen</b><br/>선택"]
        policy["<b>policy 서비스</b><br/>Kratos 요청 검사<br/>Hydra 응답에 값 추가"]
        consent["<b>인가 서비스</b><br/>인가 요청 처리<br/>토큰 클레임"]
        hydra["<b>Hydra</b><br/>OAuth 2.0 · 토큰"]
        kratos["<b>Kratos</b><br/>계정 · 로그인 · 세션"]
        hookclient["<b>hook-client</b><br/>훅 요청 토큰<br/>선택"]
    end
    subgraph external["외부 서비스"]
        document{{"<b>client_id 주소</b><br/>선택"}}
        keys{{"<b>jwks_uri 주소</b><br/>선택"}}
        turnstile{{"<b>Turnstile</b><br/>선택"}}
        hook{{"<b>메일 제출 훅</b><br/>선택"}}
        db[("<b>데이터베이스</b>")]
        smtp[/"<b>SMTP 서버</b>"/]
        apphook{{"<b>애플리케이션 훅</b><br/>선택"}}
    end

    client --> envoy
    envoy -.->|"문서와 키 요청"| smokescreen
    smokescreen -.-> document
    smokescreen -.-> keys
    policy -.->|"문서 요청"| envoy
    envoy <-->|"검사"| policy
    policy -.-> turnstile
    policy -.-> hook
    envoy -->|"/consent"| consent
    hydra -.->|"키 요청"| envoy
    envoy -->|"/oauth2/ 등"| hydra
    hydra --> db
    envoy -->|"/identity/"| kratos
    kratos -.->|"훅 요청"| envoy
    kratos --> db
    kratos --> smtp
    envoy <-.->|"토큰"| hookclient
    envoy -.->|"Kratos의 훅 요청"| apphook

    classDef proxy fill:transparent,stroke:#AC6199,stroke-width:2px
    classDef go fill:transparent,stroke:#00ADD8,stroke-width:2px
    classDef ory fill:transparent,stroke:#5528FF,stroke-width:2px
    classDef infra fill:transparent,stroke:#607D8B,stroke-width:2px
    classDef opt fill:transparent,stroke:#F38020,stroke-width:2px,stroke-dasharray:5 4
    class envoy proxy
    class policy,consent go
    class kratos,hydra ory
    class db,smtp infra
    class turnstile,hook,smokescreen,document,keys,hookclient,apphook opt
    style ns fill:transparent,stroke:#2496ED,stroke-width:2px,stroke-dasharray:6 4
    style external fill:transparent,stroke:#B0BEC5,stroke-width:1px,stroke-dasharray:3 3
```

점선은 게스트 기능이나 URL `client_id`를 켰거나 `MAIL_SUBMIT_HOOK_URL`을 설정했을 때만 발생하는 호출입니다([외부 호출](../reference/outbound.md)).

`CLIENT_ID_METADATA_RESOLVER`를 설정하면 Smokescreen은 호스트 이름을 policy 서비스와 Envoy를 거쳐 그 주소에 묻습니다([문서 주소의 이름 풀이](../features/client-id-metadata.md#문서-주소의-이름-풀이)).

## 서비스 사이의 호출

```mermaid
%%{init: {"flowchart": {"curve": "monotoneX"}}}%%
flowchart LR
    consent["<b>인가 서비스</b>"]
    policy["<b>policy 서비스</b>"]
    kratos["<b>Kratos</b>"]
    hookclient["<b>hook-client</b>"]
    hydra["<b>Hydra</b>"]

    hydra -->|"토큰 갱신 훅"| consent
    consent -->|"인가 요청 조회, 수락, 거부<br/>관리 API"| hydra
    consent -->|"세션 조회 · 공개 API<br/>계정 조회 · 관리 API"| kratos
    policy -->|"세션 조회<br/>공개 API"| kratos
    kratos -->|"로그인 요청 조회, 수락<br/>관리 API"| hydra
    policy -.->|"URL client_id 클라이언트<br/>조회, 생성, 수정, 삭제 · 관리 API"| hydra
    hookclient -.->|"등록 · 관리 API<br/>토큰 · 공개 API"| hydra

    classDef proxy fill:transparent,stroke:#AC6199,stroke-width:2px
    classDef go fill:transparent,stroke:#00ADD8,stroke-width:2px
    classDef ory fill:transparent,stroke:#5528FF,stroke-width:2px
    classDef infra fill:transparent,stroke:#607D8B,stroke-width:2px
    classDef opt fill:transparent,stroke:#F38020,stroke-width:2px,stroke-dasharray:5 4
    class policy,consent,hookclient go
    class kratos,hydra ory
```

점선은 `CLIENT_ID_METADATA_ENABLED`를 켰거나 `KRATOS_HOOK_URL`을 설정했을 때만 발생하는 호출입니다. 각 호출의 시점과 주고받는 값은 [Kratos와 Hydra](kratos-hydra.md)에 있습니다.

## 구간별 인증 수단

| 구간 | 인증 수단 |
| --- | --- |
| 화면 → Kratos(`/identity/`) | Kratos 세션 쿠키. 제출에는 플로우의 `csrf_token`을 함께 보냅니다 |
| 화면 → 인가 서비스(`/consent`) | Kratos 세션 쿠키 |
| 앱 → Hydra(`/oauth2/token`) | 인가 코드와 PKCE의 `code_verifier`, 또는 리프레시 토큰. 비밀 값이 있는 클라이언트는 클라이언트 비밀 값 |
| 앱 → 애플리케이션 서버 | Hydra가 발급한 액세스 토큰(JWT). 애플리케이션 서버가 JWKS로 검증합니다 |
| 애플리케이션 서버 → 관리 경로(`/identity/admin/`) | 관리 토큰(JWT). Envoy가 검증합니다([관리 API](../features/admin-api.md)) |
| policy 서비스 → Kratos 공개 API | 요청에 실려 온 세션 쿠키나 `X-Session-Token` |
| 인가 서비스 → Kratos 공개 API | 요청에 실려 온 세션 쿠키나 `X-Session-Token` |
| 인가 서비스 → Kratos, Hydra 관리 API | 없음. 관리 API는 네임스페이스 안에서만 접근할 수 있습니다 |
| Kratos → Hydra 관리 API | 없음. 관리 API는 네임스페이스 안에서만 접근할 수 있습니다 |
| Hydra → 인가 서비스(토큰 갱신 훅) | 없음. 훅 경로는 네임스페이스 안에서만 접근할 수 있습니다 |
| Kratos → Envoy 훅 리스너 | 없음. 훅 리스너는 네임스페이스 안에서만 접근할 수 있습니다 |
| policy 서비스, Hydra → Envoy 클라이언트 정보 리스너 | 없음. 클라이언트 정보 리스너는 네임스페이스 안에서만 접근할 수 있습니다 |
| Smokescreen → policy 서비스(DNS 질의) | 없음. DNS 질의를 받는 주소는 네임스페이스 안에서만 접근할 수 있습니다 |
| policy 서비스 → Envoy DNS over HTTPS 리스너 | 없음. DNS over HTTPS 리스너는 네임스페이스 안에서만 접근할 수 있습니다 |
| Envoy DNS over HTTPS 리스너 → DNS over HTTPS resolver | 없음. 서버 인증서를 resolver 주소의 호스트 이름으로 확인합니다 |
| Envoy 클라이언트 정보 리스너 → `client_id` 주소 | 없음. 서버 인증서를 `client_id`의 호스트 이름으로 확인합니다 |
| Envoy 클라이언트 정보 리스너 → `jwks_uri` 주소 | 없음. 서버 인증서를 `jwks_uri`의 호스트 이름으로 확인합니다 |
| Envoy 훅 리스너 → `hook-client` | 없음. `hook-client`는 네임스페이스 안에서만 접근할 수 있습니다 |
| `hook-client` → Hydra 관리 API(`/admin/clients`) | 없음. 관리 API는 네임스페이스 안에서만 접근할 수 있습니다 |
| `hook-client` → Hydra(`/oauth2/token`) | 훅 클라이언트의 id와 비밀 값(`client_secret_post`) |
| Envoy 훅 리스너 → 애플리케이션 훅 | Hydra가 발급한 액세스 토큰(JWT). 애플리케이션이 JWKS로 검증합니다([훅 요청 확인](../features/guest.md#훅-요청-확인)) |

## 경로 구분

Envoy는 경로를 정규화한 다음 `/identity/`로 시작하는지 확인합니다. 대소문자를 구분합니다. `/identity/`로 시작하면 접두사를 제거한 경로를 Kratos로 전달합니다. `/identity/admin/` 아래의 요청은 [관리 API](../features/admin-api.md)의 규칙을 따릅니다. `/consent`와 `/consent/`로 시작하는 경로는 인가 서비스로, 아래 표의 Hydra 경로는 Hydra로 경로를 그대로 전달합니다. Hydra 경로는 `/health/ready`를 빼고 끝에 `/`가 하나 붙어도 전달합니다. `/health/alive`와 `/health/ready`는 [상태 확인](#상태-확인)의 규칙을 따릅니다.

그 밖의 경로로 온 요청은 전달하지 않고 본문 없이 404로 응답합니다. Hydra의 기기 인가(`/oauth2/device/auth`), 동적 클라이언트 등록(`/oauth2/register`), `/credentials`도 전달하지 않습니다.

{% include-markdown "../_generated/paths.md" %}

!!! warning "접두사와 일치하지 않는 경로"
    접두사는 끝의 슬래시까지 포함한 `/identity/`입니다. 표의 `/identity`처럼 슬래시가 없는 경로나 `/Identity/x`처럼 대소문자가 다른 경로는 접두사와 일치하지 않으므로 Envoy가 404로 응답합니다. Kratos를 호출하는 클라이언트는 반드시 `/identity/`로 시작하는 주소를 사용해야 합니다.

정규화 과정에서 `..`과 `.`이 해석됩니다. `/a/../identity/x`는 Kratos의 `/x`로, `/identity/../oauth2/token`은 Hydra의 `/oauth2/token`으로 전달됩니다.

겹친 슬래시는 하나로 합칩니다. `/oauth2//auth`는 `/oauth2/auth`와, `/identity//sessions/whoami`는 `/identity/sessions/whoami`와 같게 처리합니다. 슬래시만 둘 이상인 경로(`//`, `///`)는 `//`가 됩니다.

경로에 퍼센트 인코딩된 슬래시나 역슬래시(`%2F`, `%5C`)가 있는 요청은 전달하지 않고 본문 없이 400으로 응답합니다. 소문자로 적은 `%2f`, `%5c`도 같습니다. 쿼리 문자열은 바꾸거나 검사하지 않으므로, 쿼리 문자열의 값은 `redirect_uri=https%3A%2F%2Fapp.example.com%2Fcallback`처럼 인코딩해 보냅니다.

## 요청 처리 Flow

Envoy는 Kratos로 가는 요청 중 메서드가 POST, PUT, PATCH, DELETE이거나 경로가 [셀프서비스 제출 경로](checks.md)인 요청만 전달하기 전에 policy 서비스를 호출합니다. 세션 조회(`/sessions/whoami`)나 플로우 생성·조회 같은 나머지 Kratos 요청과 인가 서비스로 가는 요청은 policy 서비스를 거치지 않습니다. Hydra로 가는 요청은 [응답을 고치는 경로](#hydra-요청)만 policy 서비스를 거칩니다. Kratos 셀프서비스 플로우의 제출 요청은 다음과 같이 처리됩니다.

```mermaid
sequenceDiagram
    participant C as 클라이언트
    participant E as Envoy
    participant P as policy 서비스
    participant K as Kratos
    C->>E: POST /identity/self-service/login?flow=...
    E->>E: 경로 정규화, 본문 수신(크기 제한 적용)
    E->>E: 클라이언트 주소별 요청 제한
    E->>P: 요청 헤더
    P-->>E: 본문 요청
    E->>P: 요청 본문
    P->>P: 검사 단계를 순서대로 실행
    alt 검사에서 거부
        P-->>E: 즉시 응답
        E-->>C: JSON 오류 응답
    else 모든 검사 통과
        P-->>E: 수정한 본문, 식별자별 요청 제한의 키
        E->>E: 식별자별 요청 제한
        E->>K: 접두사를 제거한 경로, Host는 Kratos 주소
        K-->>E: 응답
        E->>P: 응답 헤더(메일 발송 요청만)
        P-->>E: 변경 없음
        E-->>C: 응답
    end
```

policy 서비스는 셀프서비스 제출 경로로 들어온 GET 이외의 요청만 본문까지 받아 검사하고, 나머지 요청은 헤더만으로 검사합니다. 검사 단계와 순서는 [검사 순서](checks.md)를 참고하세요.

[요청 제한](../features/rate-limits.md)은 Envoy가 적용합니다. 클라이언트 주소별 제한을 초과한 요청은 policy 서비스를 호출하지 않고 429로 응답하며, 식별자별 제한은 policy 서비스의 검사를 모두 통과한 요청에만 적용됩니다. Kratos의 응답 본문은 policy 서비스로 보내지 않습니다.

### Kratos와 Hydra 전달 헤더

Envoy는 공개 리스너로 받은 요청의 헤더를 다음과 같이 처리하고, 그 외의 헤더는 그대로 전달합니다.

| 요청 헤더 | Envoy의 처리 |
| --- | --- |
| `X-Forwarded-For` | 받은 값 끝에 Envoy에 연결한 쪽의 주소를 덧붙입니다 |
| `X-Forwarded-Proto` | `TRUSTED_PROXY_HOPS`가 0이면 `http`로 설정하고, 1 이상이면 받은 값을 전달합니다 |
| `X-Request-Id` | 새 값으로 바꿉니다. [접근 로그](../reference/logs.md#접근-로그)의 `request_id`와 같은 값입니다 |
| `x-envoy-`로 시작하는 헤더 | 클라이언트가 보낸 것은 제거합니다. `X-Envoy-External-Address`에는 Envoy가 정한 [클라이언트 주소](../features/proxy.md#클라이언트-주소)를 넣습니다 |

{% include-markdown "../_generated/headers.md" %}

!!! note "Kratos 세션의 기기 주소"
    Kratos는 세션의 기기 정보(`devices[].ip_address`)를 `True-Client-IP`, `Cf-Connecting-IP`, `X-Real-IP`, `X-Forwarded-For` 순서로 읽어 기록합니다. Envoy는 이 헤더들을 그대로 전달하므로, 앞단 프록시가 걸러 내지 않으면 클라이언트가 보낸 값이 기록될 수 있습니다. 클라이언트 주소는 접근 로그의 `client`를 기준으로 확인하세요.

### Kratos 응답

Envoy는 Kratos 응답을 `Set-Cookie`를 포함해 그대로 반환합니다. 리다이렉트 응답은 따라가지 않고 `Location` 헤더와 함께 반환합니다. 세션은 브라우저 플로우에서는 쿠키(`ory_kratos_session`)로, API 플로우에서는 `X-Session-Token` 헤더로 전달됩니다.

### Hydra 요청

Hydra로 가는 요청 중 다음 경로는 policy 서비스가 응답을 고칩니다. 끝에 `/`가 하나 붙은 경로도 같습니다.

| 경로 | 대상 응답 | 추가하는 값 |
| --- | --- | --- |
| `/oauth2/auth` | 클라이언트의 `redirect_uri`로 보내는 인가 응답(성공과 오류) | `iss`([인가 응답](../features/clients.md#인가-응답)) |
| `/.well-known/openid-configuration`, `/.well-known/oauth-authorization-server` | discovery 문서 | `authorization_response_iss_parameter_supported` |

같은 경로에서 로그인 화면, 인가 서비스, Hydra의 오류 화면으로 보내는 응답은 바꾸지 않습니다. 응답에 이 값이 이미 있으면 추가하지 않습니다.

discovery 문서에서는 전달하지 않는 엔드포인트의 필드(`device_authorization_endpoint`, `credentials_endpoint_draft_00`, `credentials_supported_draft_00`)를 뺍니다.

discovery 문서와 `response_mode=form_post`의 인가 응답은 `Content-Length` 없이 반환됩니다. HTTP/1.1에서는 chunked로 전송됩니다.

`CLIENT_ID_METADATA_ENABLED`를 켜면 `/oauth2/auth`와 `/oauth2/token`의 요청도 policy 서비스가 처리합니다. URL `client_id`의 문서를 읽고 클라이언트를 확인한 뒤 Hydra로 전달합니다([URL client_id](../features/client-id-metadata.md)). 문서에 포트 없이 적은 `localhost` 주소의 `redirect_uri`는 표기를 바꿔 전달하고 인가 응답에서 되돌립니다([localhost 주소의 등록](../features/client-id-metadata.md#localhost-주소의-등록)).

문서를 정한 기간 안에 확인하지 못한 URL `client_id` 클라이언트의 `/oauth2/token` 요청은 Hydra로 전달하지 않고 policy 서비스가 400으로 응답합니다. 확인에 필요한 Hydra 관리 API 요청이 실패하면 503으로 응답합니다([거절한 토큰 요청](../features/client-id-metadata.md#거절한-토큰-요청)).

그 밖의 Hydra 요청은 policy 서비스를 거치지 않습니다. 본문 크기가 제한을 넘는 요청에는 413으로 응답합니다([본문 크기 제한](../reference/limits.md#envoy의-시간과-본문-크기-제한)). 헤더는 위의 첫 번째 표와 같이 처리합니다.

### policy 서비스 장애

!!! danger "policy 서비스 중단 시 검사 대상 요청 실패"
    Envoy는 policy 서비스에 연결할 수 없으면 policy 서비스가 검사하는 Kratos 요청과 Hydra의 `/oauth2/auth`, discovery 문서 요청을 전달하지 않고 500으로 응답합니다. 로그인, 회원 가입, 이메일 인증, 계정 복구, 설정 변경을 할 수 없고, 클라이언트가 로그인을 시작할 수 없습니다. discovery 문서를 읽는 클라이언트와 애플리케이션 서버의 요청도 실패합니다. `CLIENT_ID_METADATA_ENABLED`를 켰으면 `/oauth2/token` 요청도 실패합니다. 이 기능을 껐을 때의 `/oauth2/token`과 `/.well-known/jwks.json` 등 나머지 Hydra 요청과 나머지 Kratos 요청, 인가 서비스로 가는 요청은 그대로 전달합니다. `/health/alive`와 `/health/ready`는 503으로 응답합니다.

구현을 수정할 때는 [서비스 구성과 문제 추적](../contribute/services.md)의 증상별 코드·테스트 위치를 참고하세요.

## 상태 확인

`/health/alive`는 프로세스가 살아 있는지 답하며 Envoy가 직접 응답합니다. Envoy가 주기적으로 검사하는 policy 서비스, 인가 서비스, Kratos, Hydra와 `KRATOS_HOOK_URL`을 설정했으면 `hook-client`, `CLIENT_ID_METADATA_ENABLED`를 켰으면 Smokescreen이 모두 정상이면 200, 하나라도 비정상이면 503입니다.

| 상황 | 응답 |
| --- | --- |
| 모두 정상 | 200 `{"status":"ok"}` |
| 하나라도 비정상 | 503 `{"status":"unavailable"}` |

본문의 `Content-Type`은 `application/json`입니다. 경로가 정확히 `/health/alive`인 요청에는 메서드, 쿼리 문자열과 상관없이 같은 상태로 답합니다. `HEAD` 응답에는 본문이 없습니다. policy 서비스의 검사와 요청 제한, 앞단 프록시 확인은 적용되지 않습니다.

Smokescreen이 중단되면 클라이언트 정보 문서를 새로 받아야 하는 인가 요청은 503으로, 키를 새로 받아야 하는 `private_key_jwt` 클라이언트의 토큰 요청은 500으로 실패합니다. 나머지 요청은 그대로 처리합니다.

Envoy는 각 서비스의 상태를 다음과 같이 주기적으로 확인합니다.

{% include-markdown "../_generated/health.md" %}

중단됐던 서비스가 다시 응답하면 이 검사가 연속 2회 성공한 뒤에 정상으로 판정됩니다. `/health/alive`와 `/health/ready`는 그 전까지 503입니다.

`/health/ready`는 요청을 처리할 준비가 됐는지 답합니다. `/health/alive`가 200인 상태이고 Kratos와 Hydra가 각자의 데이터베이스를 쓸 수 있을 때만 200입니다.

Envoy는 `/health/ready` 요청을 받으면 다음 순서로 확인합니다. 앞 단계에서 실패하면 다음 단계로 가지 않습니다.

1. 모든 클라이언트의 요청을 합해 세는 요청 제한을 적용합니다.
2. `/health/alive`가 200인 상태인지 확인합니다.
3. Kratos에 `/health/ready`로 묻습니다.
4. Kratos가 200으로 답하면 요청을 Hydra의 `/health/ready`로 전달합니다.

Kratos와 Hydra는 각자의 데이터베이스 연결과 마이그레이션까지 확인해 답합니다.

| 상황 | 응답 |
| --- | --- |
| `/health/alive`가 200인 상태이고 Kratos와 Hydra가 모두 준비됨 | 200 `{"status":"ok"}` |
| `/health/alive`가 503인 상태 | 503 `{"status":"unavailable"}`. Kratos와 Hydra에는 묻지 않음 |
| Kratos가 준비되지 않았거나, 연결할 수 없거나, `HEALTH_READY_TIMEOUT`(기본 5초) 안에 답하지 않음 | 503 `{"status":"unavailable"}`. Hydra에는 묻지 않음 |
| Hydra가 준비되지 않음 | 503과 Hydra가 보낸 본문 |
| Hydra에 연결할 수 없음 | 503 `{"status":"unavailable"}` |
| Hydra가 `HEALTH_READY_TIMEOUT` 안에 답하지 않음 | 504 `{"status":"unavailable"}` |
| 요청 제한을 초과함 | 429. Kratos와 Hydra에는 묻지 않음 |

Envoy가 답하는 본문의 `Content-Type`은 `application/json`입니다. `HEAD` 요청에는 `GET`과 같은 상태를 본문 없이 답합니다. `GET`과 `HEAD`가 아닌 메서드에는 모두 준비된 상태에서도 200이 아니라 405로 답합니다.

`HEALTH_READY_TIMEOUT`은 Kratos와 Hydra에 각각 적용됩니다. 요청 하나는 이 값의 두 배까지 걸릴 수 있습니다.

Envoy는 `/health/ready` 요청을 처리할 때만 Kratos와 Hydra의 `/health/ready`를 호출합니다. Envoy의 주기적인 상태 확인은 두 서비스의 `/health/alive`를 호출하며, 이 호출은 데이터베이스에 접속하지 않습니다.

클라이언트나 모니터링 도구가 주기적으로 요청할 경로는 데이터베이스 접속 여부를 기준으로 고릅니다.

| 요청 경로 | 데이터베이스 접속 |
| --- | --- |
| `/health/alive` | 없음 |
| `/health/ready` | 위 순서의 2단계까지 통과한 요청마다 접속 |

경로가 정확히 `/health/ready`인 요청에는 쿼리 문자열과 상관없이 같게 답합니다. policy 서비스의 검사와 앞단 프록시 확인은 적용되지 않습니다. 접근 로그에는 남습니다.

`/health/ready` 요청은 모든 클라이언트를 합해 5번까지 연달아 받고, 사용한 횟수는 1초마다 한 번씩 다시 채웁니다. `/health/alive`가 503인 상태라서 503으로 답한 요청도 횟수에 포함됩니다. 초과한 요청에는 Envoy가 `Retry-After` 헤더와 함께 429로 응답합니다([요청 제한](../features/rate-limits.md#제한-초과-요청)).

이 제한은 `RATE_LIMIT_ENABLED`와 상관없이 항상 적용됩니다. `/health/ready` 요청은 클라이언트 주소별 제한에 세지 않습니다.

### 상태 확인 실패 원인

Envoy가 답하는 `{"status":"unavailable"}`에는 어느 서비스가 원인인지 들어 있지 않습니다. `/health/ready`가 이 본문으로 답하면 `/health/alive`를 요청해 원인을 나눕니다.

- 503이면 Envoy의 주기적인 상태 확인에 정상으로 답하지 않는 컨테이너가 있습니다. 각 컨테이너의 실행 상태와 로그를 확인합니다.
- 200이면 Kratos나 Hydra가 원인입니다. `/health/ready` 요청의 [접근 로그](../reference/logs.md#접근-로그)에서 `response_flags`를 확인합니다.

| `/health/alive`가 200일 때의 `response_flags` | 원인 |
| --- | --- |
| `UAEX` | Kratos가 준비되지 않았거나, 연결할 수 없거나, `HEALTH_READY_TIMEOUT` 안에 답하지 않음 |
| `UF`, `UC` | Hydra에 연결할 수 없거나 Hydra가 응답 전에 연결을 끊음 |
| `UT` | Hydra가 `HEALTH_READY_TIMEOUT` 안에 답하지 않음 |

Hydra가 준비되지 않았으면 `response_flags`는 `-`이고, 응답 본문은 Hydra가 보낸 본문입니다.

`/health/ready` 요청의 `upstream_cluster`는 Hydra에 묻지 않은 요청에도 `hydra`로 남습니다.
