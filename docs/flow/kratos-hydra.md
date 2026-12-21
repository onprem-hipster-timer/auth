# Kratos와 Hydra

Kratos는 계정과 세션을, Hydra는 클라이언트와 토큰을 관리합니다. 두 서비스는 서로의 데이터베이스를 읽지 않으며, 관리 API 호출과 브라우저 이동으로만 연결됩니다. 인가 서비스는 Hydra의 인가 요청을 처리하면서 Kratos의 계정 정보를 토큰 클레임으로 옮깁니다.

클라이언트와 로그인 화면이 따르는 순서는 [로그인](login.md)에 있습니다.

## 역할

| | Kratos | Hydra |
| --- | --- | --- |
| 관리하는 데이터 | 계정(identity), 자격 증명, 세션, 셀프서비스 플로우 | 클라이언트, 로그인 요청과 인가 요청, 인가 코드, 토큰, 서명 키 |
| 데이터베이스 | `KRATOS_DATABASE` | `HYDRA_DATABASE` |
| 사용자 확인 결과 | 세션 쿠키(`ory_kratos_session`) 또는 세션 토큰 | 액세스 토큰, ID 토큰, 리프레시 토큰 |
| 공개 API | Envoy의 `/identity/` | Envoy의 `/oauth2/` 등 |
| 관리 API | 네임스페이스 안에서만 접근 | 네임스페이스 안에서만 접근 |

Hydra는 인가 요청을 받으면 로그인과 인가를 외부에 맡기고, 결과를 관리 API로 받습니다. 로그인은 Kratos가, 인가은 인가 서비스가 처리합니다.

## 서비스 간 호출

```mermaid
flowchart TB
    subgraph own["auth의 서비스"]
        consent["<b>인가 서비스</b>"]
        hookclient["<b>hook-client</b>"]
    end
    subgraph ory["Ory"]
        direction LR
        kratos["<b>Kratos</b>"]
        hydra["<b>Hydra</b>"]
    end

    kratos -- "① 로그인 요청 조회, 수락" --> hydra
    consent -- "② 인가 요청 조회, 수락, 거부" --> hydra
    consent -- "③ 세션 조회, 계정 조회" --> kratos
    hydra -- "④ 토큰 갱신 훅" --> consent
    hookclient -. "⑤ 훅 클라이언트 등록, 토큰 발급" .-> hydra

    classDef go fill:transparent,stroke:#00ADD8,stroke-width:2px
    classDef ory fill:transparent,stroke:#5528FF,stroke-width:2px
    class consent,hookclient go
    class kratos,hydra ory
    style own fill:transparent,stroke:#00ADD8,stroke-width:1px,stroke-dasharray:3 3
    style ory fill:transparent,stroke:#5528FF,stroke-width:1px,stroke-dasharray:3 3
```

| | 호출 | 요청 | 시점 |
| --- | --- | --- | --- |
| ① | Kratos → Hydra 관리 API | `GET /admin/oauth2/auth/requests/login`, `PUT /admin/oauth2/auth/requests/login/accept` | `login_challenge`가 있는 로그인 플로우를 만들 때, 그 플로우의 로그인이 성공했을 때 |
| ② | 인가 서비스 → Hydra 관리 API | `GET /admin/oauth2/auth/requests/consent`, `PUT /admin/oauth2/auth/requests/consent/accept`, `PUT /admin/oauth2/auth/requests/consent/reject` | 브라우저가 `/consent`에 왔을 때, 인가 화면이 결정을 제출했을 때 |
| ③ | 인가 서비스 → Kratos | `GET /sessions/whoami`(공개 API), `GET /admin/identities/<id>`(관리 API) | 인가 화면의 요청을 받았을 때, 인가 요청을 수락하기 전, 토큰을 갱신할 때 |
| ④ | Hydra → 인가 서비스 | `POST /hooks/refresh-token` | 리프레시 토큰으로 토큰을 갱신할 때마다 |
| ⑤ | `hook-client` → Hydra | `DELETE /admin/clients/<id>`, `POST /admin/clients`(관리 API), `POST /oauth2/token`(공개 API) | 등록은 프로세스의 첫 토큰 요청 때, 토큰 발급은 Kratos가 훅을 호출하는데 받아 둔 토큰이 없거나 갱신 시점이 지났을 때([훅 요청 토큰](../features/guest.md#훅-요청-토큰)) |

점선은 `KRATOS_HOOK_URL`을 설정했을 때만 발생하는 호출입니다.

Hydra에서 로그인 화면과 인가 서비스로 넘어가는 단계는 브라우저 이동(302)입니다.

## 로그인에서 토큰 발급까지

브라우저 이동은 점선으로, 서비스 간 호출은 실선으로 표시했습니다. 로그인 화면이 Kratos에 보내는 요청은 [로그인 화면의 요청](login.md#로그인-화면의-요청)에 있습니다.

```mermaid
sequenceDiagram
    autonumber
    participant B as 브라우저와<br/>로그인 화면
    participant H as Hydra
    participant K as Kratos
    participant S as 인가 서비스

    B-->>H: 인가 요청
    H-->>B: 로그인 화면으로 이동<br/>(login_challenge)
    B->>K: 로그인 플로우 생성<br/>(login_challenge)
    K->>H: 로그인 요청 조회
    B->>K: 로그인 제출
    K->>H: 로그인 수락<br/>(subject = identity id)
    H-->>K: 이동할 주소
    K-->>B: 422 redirect_browser_to
    B-->>H: 인가 요청으로 복귀<br/>(login_verifier)
    H-->>B: /consent로 이동<br/>(consent_challenge)
    B-->>S: GET /consent
    S->>H: 인가 요청 조회
    S->>K: 계정 조회<br/>(subject)
    S->>H: 인가 요청 수락<br/>(scope, audience, 클레임)
    H-->>S: 이동할 주소
    S-->>B: Hydra로 이동
    B-->>H: 인가 요청으로 복귀<br/>(consent_verifier)
    H-->>B: redirect_uri로 이동<br/>(code)
```

| 순서 | 내용 |
| --- | --- |
| 1-2 | Hydra가 로그인 요청을 만들고 `login_challenge`를 로그인 화면 주소에 붙여 브라우저를 보냅니다 |
| 3-4 | Kratos가 `login_challenge`로 Hydra의 로그인 요청을 조회해 플로우에 연결합니다 |
| 5-8 | 로그인이 성공하면 Kratos가 identity id를 `subject`로 로그인 요청을 수락합니다. Hydra가 반환한 주소를 Kratos가 로그인 화면에 422로 전달합니다 |
| 9-11 | Hydra가 인가 요청을 만들고 `consent_challenge`를 붙여 브라우저를 인가 서비스로 보냅니다 |
| 12-15 | 인가 서비스가 인가 요청의 `subject`로 Kratos의 계정을 조회하고, 계정 정보로 만든 클레임과 함께 인가 요청을 수락합니다. 인가 화면이 필요한 클라이언트는 이 사이에 [인가 화면](../features/consent.md#인가-화면)을 거칩니다 |
| 16-18 | Hydra가 인가 코드를 발급합니다. 클라이언트는 이 코드로 토큰을 받습니다([클라이언트와 토큰](../features/clients.md#인가-요청과-토큰-요청)) |

## 토큰 갱신

토큰을 갱신할 때는 Hydra가 인가 서비스를 호출하고, 인가 서비스가 Kratos의 계정을 조회합니다.

```mermaid
sequenceDiagram
    autonumber
    participant C as 클라이언트
    participant H as Hydra
    participant S as 인가 서비스
    participant K as Kratos

    C->>H: POST /oauth2/token<br/>(refresh_token)
    H->>S: POST /hooks/refresh-token<br/>(subject)
    S->>K: 계정 조회
    K-->>S: 계정 정보
    S-->>H: 클레임
    H-->>C: 새 액세스 토큰, ID 토큰,<br/>리프레시 토큰
```

계정이 삭제되었거나 비활성화되어 있으면 인가 서비스가 갱신을 거부합니다([갱신 시 계정 확인](../features/clients.md#갱신-시-계정-확인)).

## 교환 값

| 값 | 만드는 쪽 | 받는 쪽 | 용도 |
| --- | --- | --- | --- |
| `login_challenge` | Hydra | 로그인 화면, Kratos | 로그인 플로우를 Hydra의 로그인 요청에 연결합니다 |
| `subject` | Kratos(identity id) | Hydra, 인가 서비스 | 로그인한 계정을 가리킵니다. 토큰의 `sub`가 됩니다 |
| `consent_challenge` | Hydra | 인가 서비스, 인가 화면 | 인가 요청을 가리킵니다 |
| 계정 클레임(`schema_id`, `email`, `email_verified`, `name`) | 인가 서비스(Kratos의 계정 정보) | Hydra | 액세스 토큰과 ID 토큰에 들어갑니다([토큰 클레임](../features/clients.md#토큰-클레임)) |
| `login_verifier`, `consent_verifier` | Hydra | Hydra | 로그인과 인가를 마친 브라우저가 인가 요청으로 돌아올 때 붙습니다 |

## 연결 설정

두 서비스를 연결하는 설정은 `config` 단계와 `deploy/compose.yaml`이 정하며 운영자 설정 파일로 바꿀 수 없습니다([고정된 설정](../reference/ory.md#고정된-설정)).

| 서비스 | 설정 | 값 | 연결하는 것 |
| --- | --- | --- | --- |
| Kratos | `oauth2_provider.url` | Hydra 관리 API 주소 | ① 로그인 요청 조회와 수락 |
| Hydra | `urls.login` | `KRATOS_LOGIN_UI_URL` | 로그인 화면으로의 브라우저 이동 |
| Hydra | `urls.consent` | `AUTH_PUBLIC_URL` 뒤의 `/consent` | 인가 서비스로의 브라우저 이동 |
| Hydra | `urls.logout` | `AUTH_PUBLIC_URL` 뒤의 `/consent/logout` | 로그아웃 요청에서 인가 서비스로의 브라우저 이동 |
| Hydra | `urls.post_logout_redirect` | `AUTH_PUBLIC_URL` 뒤의 `/` | `post_logout_redirect_uri`가 없는 로그아웃을 마친 브라우저의 이동 |
| Hydra | `urls.identity_provider.url` | Kratos 관리 API 주소 | 로그아웃을 마친 뒤 Kratos 세션 끝내기 |
| Hydra | `oauth2.refresh_token_hook` | 인가 서비스의 `/hooks/refresh-token` | ④ 토큰 갱신 훅 |
| Hydra | `oauth2.allowed_top_level_claims` | 계정 클레임의 이름 | 인가 서비스가 정한 클레임을 액세스 토큰의 최상위에 넣기 |

## 세션과 토큰의 관계

Kratos 세션과 Hydra의 토큰은 따로 관리됩니다. Kratos 세션은 로그인 화면이 사용자를 확인하는 데 쓰이고, 애플리케이션 서버는 Hydra의 토큰만 검증합니다.

| 상황 | Kratos 세션 | Hydra 토큰 |
| --- | --- | --- |
| 리프레시 토큰 폐기(`POST /oauth2/revoke`) | 유지됩니다 | 그 리프레시 토큰으로 갱신할 수 없습니다 |
| `id_token_hint`를 붙인 로그아웃 엔드포인트(`GET /oauth2/sessions/logout`) | Hydra가 종료합니다 | Hydra가 기억한 로그인이 지워집니다. 발급된 토큰은 유지되고 갱신도 계속 처리됩니다 |
| Kratos 세션 종료 또는 만료 | 종료됩니다 | 유지됩니다. 갱신도 계속 처리됩니다 |
| 비밀번호 변경, 계정 복구 | 다른 세션이 모두 만료됩니다 | 유지됩니다 |
| 계정 삭제 또는 비활성화 | Kratos가 세션을 인정하지 않습니다 | 갱신이 거부됩니다. 발급된 액세스 토큰은 만료 시각까지 서명 검증을 통과합니다 |

API 플로우(`/identity/self-service/login/api`)의 로그인은 Hydra에 전달되지 않으므로 세션 토큰만 받습니다([API 플로우](login.md#api-플로우)).
