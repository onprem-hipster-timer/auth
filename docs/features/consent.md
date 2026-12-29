# 인가

인가는 사용자의 계정으로 클라이언트가 토큰을 받아도 되는지 정하는 단계입니다(Hydra의 consent). 주소와 설정 이름에는 Hydra의 용어인 `consent`가 그대로 쓰입니다.

## 인가 서비스

인가 서비스는 Hydra가 맡기는 인가를 처리하는 프로세스입니다. policy 서비스와 같은 이미지를 `consent` 명령으로 실행합니다. 사용자를 확인하는 일은 Kratos에, 토큰을 발급하는 일은 Hydra에 맡기고, 그 사이에서 수락 여부와 토큰에 넣을 계정 클레임을 정합니다.

```mermaid
flowchart TB
    subgraph callers["요청하는 쪽"]
        direction LR
        browser(["브라우저, 인가 화면<br/>Envoy의 /consent"])
        hook(["Hydra<br/>토큰 갱신 훅"])
    end
    consent["<b>인가 서비스</b><br/>수락 여부 · 계정 클레임"]
    subgraph ory["호출하는 대상"]
        direction LR
        hydra["<b>Hydra 관리 API</b><br/>인가·로그아웃 요청 조회, 수락, 거부"]
        kratosadmin["<b>Kratos 관리 API</b><br/>계정 조회"]
        kratos["<b>Kratos 공개 API</b><br/>세션 조회"]
    end
    browser --> consent
    hook --> consent
    consent --> hydra
    consent --> kratosadmin
    consent --> kratos

    classDef go fill:transparent,stroke:#00ADD8,stroke-width:2px
    classDef ory fill:transparent,stroke:#5528FF,stroke-width:2px
    class consent go
    class hydra,kratosadmin,kratos ory
    style callers fill:transparent,stroke:#B0BEC5,stroke-width:1px,stroke-dasharray:3 3
    style ory fill:transparent,stroke:#5528FF,stroke-width:1px,stroke-dasharray:3 3
```

| 받는 요청 | 보내는 쪽 | 경로 | 하는 일 |
| --- | --- | --- | --- |
| `GET /consent` | 브라우저(Hydra가 이동시킴) | Envoy | 인가 요청을 바로 수락하거나 인가 화면으로 보냅니다([화면 없는 수락](#화면-없는-수락)) |
| `GET /consent/request`, `POST /consent` | 인가 화면 | Envoy | 인가 요청의 내용을 반환하고, 사용자의 결정을 Hydra에 전달합니다([인가 화면](#인가-화면)) |
| `GET /consent/approvals`, `DELETE /consent/approvals` | 연결된 앱 화면 | Envoy | 사용자가 승인한 클라이언트의 목록을 반환하고, 승인을 철회합니다([승인한 클라이언트](#승인한-클라이언트)) |
| `GET /consent/logout` | 브라우저(Hydra가 이동시킴) | Envoy | 로그아웃 요청을 수락하거나 거부하거나 인가 화면으로 보냅니다([로그아웃 요청](#로그아웃-요청)) |
| `GET /consent/logout/request`, `POST /consent/logout` | 인가 화면 | Envoy | 로그아웃 요청의 내용을 반환하고, 사용자의 결정을 Hydra에 전달합니다([로그아웃 확인](#로그아웃-확인)) |
| `POST /hooks/refresh-token` | Hydra | 네임스페이스 안에서 직접 | 토큰을 갱신할 때 계정을 확인하고 클레임을 다시 정합니다([토큰 갱신](#토큰-갱신)) |

| 보내는 호출 | 대상 | 시점 |
| --- | --- | --- |
| 인가 요청 조회, 수락, 거부 | Hydra 관리 API | `/consent`, `/consent/request` 요청을 받을 때 |
| 승인 목록 조회, 철회 | Hydra 관리 API | `/consent/approvals` 요청을 받을 때 |
| 로그아웃 요청 조회, 수락, 거부 | Hydra 관리 API | `/consent/logout`, `/consent/logout/request` 요청을 받을 때 |
| 계정 조회 | Kratos 관리 API | 인가 요청을 수락하기 전, 토큰을 갱신할 때 |
| 세션 조회 | Kratos 공개 API | 인가 화면과 연결된 앱 화면의 요청을 받을 때 |

설정 항목은 `CONSENT_UI_URL`과, `client_id`가 `https://` 주소인 클라이언트에 쓰는 `CLIENT_ID_METADATA_TRUSTED_CLIENTS`, `CLIENT_ID_METADATA_READ_SCOPE`, `CLIENT_ID_METADATA_WRITE_SCOPE`, `CLIENT_ID_METADATA_OPT_IN_SCOPES`, `SECOND_FACTOR_EXEMPT_IDENTITIES`입니다([환경 변수](../reference/env.md)). 인가 요청과 계정 정보는 요청마다 Hydra와 Kratos에서 읽습니다. 전체 순서에서 인가 서비스가 호출되는 위치는 [Kratos와 Hydra](../flow/kratos-hydra.md#로그인에서-토큰-발급까지)에 있습니다.

## 인가 요청의 처리

로그인이 끝나면 Hydra는 브라우저를 `/consent`로 보냅니다. 인가 서비스는 이 요청을 받아 클라이언트에 줄 scope와 audience를 확정하고, 토큰에 넣을 계정 클레임을 Kratos의 계정 정보로 정합니다. `client_id`가 `https://` 주소인 클라이언트의 토큰에는 계정 클레임 중 `schema_id`만 넣습니다.

```mermaid
flowchart TD
    start(["GET /consent?consent_challenge=..."]) --> resource{"등록되지 않은<br/>resource"}
    resource -- "없음" --> kind{"URL client_id<br/>클라이언트"}
    kind -- "아니요" --> skip{"화면 없이<br/>수락할 수 있는 요청"}
    kind -- "예" --> sent{"resource를<br/>보낸 요청"}
    skip -- "예" --> direct{"계정이 있고<br/>active"}
    skip -- "아니요" --> ui{"CONSENT_UI_URL 설정"}
    sent -- "예" --> member{"인가 요청 사용자인<br/>회원의 세션"}
    member -- "예" --> ui
    direct -- "예" --> acceptDirect(["수락<br/>Hydra로 이동"])
    ui -- "예" --> screen["인가 화면으로 이동"]
    direct -- "아니요" --> deniedDirect(["거부(access_denied)<br/>Hydra로 이동"])
    ui -- "아니요" --> deniedEarly(["거부(access_denied)<br/>Hydra로 이동"])
    member -- "아니요" --> deniedEarly
    resource -- "있음" --> target(["거부(invalid_target)<br/>Hydra로 이동"])
    sent -- "아니요" --> target
    screen -- "POST /consent" --> decide{"accept"}
    decide -- "true" --> decided{"URL client_id<br/>클라이언트"}
    decided -- "예" --> factor{"2단계 인증을 거친 세션이거나<br/>요구하지 않는 회원"}
    factor -- "예" --> grant{"읽기, 쓰기, 선택 scope 중<br/>줄 scope"}
    grant -- "있음" --> account{"계정이 있고<br/>active"}
    account -- "예" --> accept(["수락<br/>Hydra로 이동"])
    factor -- "아니요" --> required["403 second_factor_required<br/>인가 요청은 그대로 남음"]
    required -. "2단계 인증 뒤 다시 제출" .-> decide
    decided -- "아니요" --> account
    account -- "아니요" --> denied(["거부(access_denied)<br/>Hydra로 이동"])
    grant -- "없음" --> denied
    decide -- "false" --> denied
```

## 액세스 토큰의 audience

인가 서비스가 수락할 때 액세스 토큰에 주는 audience는 인가 요청의 두 매개변수에서 정합니다.

| 매개변수 | 허용 조건 |
| --- | --- |
| `audience` | Hydra가 클라이언트에 등록된 audience와 대조합니다 |
| `resource` | 클라이언트에 등록된 audience 중 글자 하나까지 같은 값이 있어야 합니다 |

두 매개변수를 함께 보내면 두 값이 모두 `aud`에 들어갑니다. 같은 값은 한 번만 들어갑니다. `resource`를 여러 개 보내려면 매개변수를 반복합니다.

`aud`는 인가 요청에서 정해집니다. 토큰 요청에 보낸 `resource`는 사용하지 않으며, 갱신한 액세스 토큰의 `aud`는 처음 받은 토큰과 같습니다.

`resource`는 끝의 `/`, 포트 표기, 대소문자가 다르면 다른 값입니다. 등록된 값이 `https://mcp.example.com/mcp`이면 `https://mcp.example.com/mcp/`는 등록되지 않은 값입니다.

등록되지 않은 `resource`가 하나라도 있으면 인가 요청을 거부하며, 클라이언트는 `redirect_uri`에서 `error=invalid_target`을 받습니다. 인가 화면을 거치는 클라이언트의 요청은 화면을 열기 전에 거부합니다.

`client_id`가 `https://` 주소인 클라이언트의 인가 요청은 브라우저의 Kratos 세션이 인가 요청의 사용자인 회원의 세션이고 2단계 인증을 거쳤을 때만 수락합니다([2단계 인증](second-factor.md#url-client_id-클라이언트의-인가)). `SECOND_FACTOR_EXEMPT_IDENTITIES`에 적은 회원에게는 2단계 인증을 요구하지 않습니다([2단계 인증을 요구하지 않는 회원](second-factor.md#2단계-인증을-요구하지-않는-회원)).

## 화면 없는 수락

다음 요청은 인가 화면 없이 수락합니다. 요청한 scope를 모두 허용하고, [액세스 토큰의 audience](#액세스-토큰의-audience)를 줍니다.

- `--skip-consent`로 등록한 클라이언트의 요청([클라이언트 등록](../integrate/registration.md#등록-옵션))
- Hydra가 인가 화면을 생략할 수 있다고 판단한 요청(인가 요청의 `skip`이 `true`)

`client_id`가 `https://` 주소인 클라이언트([URL client_id](client-id-metadata.md))의 요청은 두 경우에도 인가 화면을 거칩니다.

## 인가 화면

그 밖의 클라이언트는 인가 화면에서 사용자의 수락이 필요합니다. `CONSENT_UI_URL`을 설정하면 인가 서비스가 브라우저를 그 주소로 보내며, 주소에 `consent_challenge`가 붙습니다. 설정하지 않으면 이런 클라이언트의 인가 요청은 `access_denied`로 거부됩니다.

인가 화면은 운영자가 만드는 웹 페이지이며, 다음 두 요청을 사용합니다. 두 요청 모두 로그인한 사용자의 Kratos 세션(쿠키 또는 `X-Session-Token`)이 필요하고, 그 세션의 계정이 인가 요청의 사용자와 같아야 합니다.

| 요청 | 응답 |
| --- | --- |
| `GET /consent/request?consent_challenge=<값>` | 200. `client_id`, `client_name`, `requested_scope`, `requested_access_token_audience` |
| `POST /consent` (JSON `{"consent_challenge": "<값>", "accept": true, "write": false, "opt_in": []}`) | 200. `{"redirect_to": "<주소>"}`. 인가 화면은 브라우저를 이 주소로 이동시킵니다 |

`requested_access_token_audience`는 수락하면 액세스 토큰에 들어갈 [audience](#액세스-토큰의-audience)입니다. 인가 요청의 `resource`도 여기에 들어 있습니다.

`requested_scope`는 클라이언트가 요청한 scope입니다. Hydra는 `offline`도 `offline_access`와 같이 리프레시 토큰을 요청하는 scope로 받으며, 응답에는 두 이름 모두 `offline_access`로 들어갑니다. 수락하면 클라이언트가 요청한 이름으로 허용됩니다.

`accept`가 `false`이면 인가 요청을 거부하며, 클라이언트는 `redirect_uri`에서 `error=access_denied`를 받습니다.

`accept`가 `true`이면 요청한 scope를 모두 허용합니다. `client_id`가 `https://` 주소인 클라이언트는 다릅니다. 쓰기 scope는 `write`가 `true`일 때만, 선택 scope는 `opt_in`에 있을 때만 허용하고, 읽기 scope와 `openid`, `offline_access`, `offline`은 요청한 대로 허용합니다. 그 밖의 scope는 허용하지 않습니다. 인가 요청을 받은 뒤 운영자가 설정에서 뺀 scope도 같습니다.

`write`는 생략할 수 있고 기본값은 `false`입니다. `opt_in`은 켠 선택 scope 이름의 목록이고, 생략하면 빈 목록과 같습니다. 둘 다 다른 클라이언트에는 쓰지 않습니다.

`opt_in`에 요청하지 않은 scope나 선택 scope가 아닌 이름이 있으면 그 이름은 무시합니다. 쓰기 scope를 요청하지 않았는데 `write`가 `true`일 때와 같습니다.

`client_id`가 `https://` 주소인 클라이언트의 인가 요청은 `accept`가 `true`여도 허용할 읽기, 쓰기, 선택 scope가 없으면 `access_denied`로 거부합니다. 쓰기 scope나 선택 scope만 요청하고 켜지 않았거나, `openid`, `offline_access`, `offline`만 요청한 경우입니다.

### URL client_id 클라이언트의 값

`client_id`가 `https://` 주소인 클라이언트의 인가 요청이면 `GET /consent/request`의 응답에 `client_id_metadata`가 더해집니다. 다른 클라이언트의 응답에는 없습니다.

```json
{
  "client_id": "https://tool.example.net/oauth/client.json",
  "client_name": "",
  "requested_access_token_audience": ["https://mcp.example.com/mcp"],
  "requested_scope": ["mcp:read", "mcp:write", "mcp:share", "offline_access"],
  "client_id_metadata": {
    "trusted": false,
    "client_id_host": "tool.example.net",
    "declared_name": "예시 도구",
    "redirect_host": "localhost",
    "loopback_redirect": true,
    "new_domain": "unknown",
    "read_requested": true,
    "write_requested": true,
    "opt_in_requested": ["mcp:share"]
  }
}
```

| 필드 | 값 |
| --- | --- |
| `trusted` | 클라이언트 이름을 보여 주는지. `client_id`가 `CLIENT_ID_METADATA_TRUSTED_CLIENTS`에 있고 `loopback_redirect`가 `false`일 때만 `true`입니다 |
| `client_id_host` | `client_id` 주소의 호스트 |
| `declared_name` | 문서의 `client_name`. 없으면 빈 문자열 |
| `redirect_host` | 인가 응답을 받을 `redirect_uri`의 호스트. 클라이언트가 보낸 표기(`localhost`, `127.0.0.1`, `::1`)입니다 |
| `loopback_redirect` | `redirect_uri`가 루프백 `http` 주소인지 |
| `new_domain` | `client_id`의 호스트가 최근 등록된 도메인의 이름이면 `yes`, 아니면 `no`, 확인하지 않았거나 확인하지 못했으면 `unknown`([최근 등록된 도메인](client-id-metadata.md#최근-등록된-도메인)) |
| `read_requested` | 읽기 scope(`CLIENT_ID_METADATA_READ_SCOPE`)를 요청했는지 |
| `write_requested` | 쓰기 scope(`CLIENT_ID_METADATA_WRITE_SCOPE`)를 요청했는지 |
| `opt_in_requested` | 요청한 선택 scope(`CLIENT_ID_METADATA_OPT_IN_SCOPES`)의 목록. `CLIENT_ID_METADATA_OPT_IN_SCOPES`에 적은 순서입니다. 요청하지 않았으면 필드가 없습니다 |

`trusted`가 `false`이면 `client_name`은 빈 문자열입니다.

!!! warning "인가 화면의 출처"
    인가 화면은 로그인 화면과 같은 조건을 충족해야 Kratos 세션 쿠키를 보낼 수 있습니다([로그인 화면의 출처](../flow/login.md#로그인-화면의-요청)).

## 승인한 클라이언트

사용자는 자신이 승인한 클라이언트를 보고 승인을 철회할 수 있습니다. 이 기능을 쓰는 연결된 앱 화면은 운영자가 로그인 화면과 같은 출처에 만드는 웹 페이지입니다([연결된 앱 화면](../integrate/screens/approvals.md)).

두 요청 모두 로그인한 사용자의 Kratos 세션(쿠키 또는 `X-Session-Token`)이 필요하고, 그 세션의 계정이 승인한 것만 다룹니다. 2단계 인증을 마치지 않은 세션은 세션이 없는 것과 같습니다.

| 요청 | 응답 |
| --- | --- |
| `GET /consent/approvals` | 200. `{"approvals": [...]}` |
| `DELETE /consent/approvals` (JSON `{"client_id": "<값>"}`) | 204. 그 클라이언트에 준 승인을 모두 철회합니다 |

### 목록

목록은 클라이언트마다 하나이고, 마지막으로 승인한 시각이 늦은 클라이언트가 앞에 옵니다.

```json
{
  "approvals": [
    {
      "client_id": "https://tool.example.net/oauth/client.json",
      "client_name": "",
      "granted_scope": ["mcp:read", "mcp:share", "offline_access"],
      "handled_at": "2026-12-05T09:30:00Z",
      "client_id_metadata": {
        "trusted": false,
        "client_id_host": "tool.example.net",
        "declared_name": "예시 도구",
        "read_granted": true,
        "write_granted": false,
        "opt_in_granted": ["mcp:share"]
      }
    },
    {
      "client_id": "partner-app",
      "client_name": "파트너 앱",
      "granted_scope": ["openid", "offline_access"],
      "handled_at": "2026-12-01T02:00:00Z"
    }
  ]
}
```

| 필드 | 값 |
| --- | --- |
| `client_id` | 클라이언트의 `client_id` |
| `client_name` | 클라이언트 이름. `client_id_metadata`의 `trusted`가 `false`이면 빈 문자열입니다 |
| `granted_scope` | 이 클라이언트에 준 scope. 여러 번 승인했으면 모두 합친 값입니다. `offline`은 `offline_access`로 들어갑니다 |
| `handled_at` | 마지막으로 승인한 시각(RFC 3339, UTC) |
| `client_id_metadata` | `client_id`가 `https://` 주소인 클라이언트에만 있습니다 |

`client_id_metadata`의 `trusted`, `client_id_host`, `declared_name`은 마지막 승인의 인가 화면이 받은 값과 같습니다([URL client_id 클라이언트의 값](#url-client_id-클라이언트의-값)). `read_granted`, `write_granted`는 읽기 scope, 쓰기 scope를 주었는지입니다. `opt_in_granted`는 준 선택 scope의 목록이고, 주지 않았으면 필드가 없습니다.

`--skip-consent`로 등록한 클라이언트는 인가 화면 없이 수락하므로 목록에 없습니다.

승인한 뒤 토큰이 모두 만료된 클라이언트도 철회하기 전까지 목록에 남습니다.

### 철회

철회하면 Hydra가 그 클라이언트에 이 사용자가 준 승인을 모두 지우고, 그 승인으로 발급한 리프레시 토큰과 액세스 토큰을 철회합니다. 철회한 리프레시 토큰으로 갱신하면 Hydra가 400 `invalid_grant`로 응답합니다.

액세스 토큰은 JWT이므로, 리소스 서버가 서명으로 확인하는 액세스 토큰은 철회한 뒤에도 만료될 때까지(`ACCESS_TOKEN_TTL`, 기본값 10분) 확인을 통과합니다. Hydra의 토큰 확인(introspection)은 철회 직후부터 `active: false`로 답합니다.

승인이 없는 클라이언트를 지정해도 204로 응답합니다. 다른 사용자가 같은 클라이언트에 준 승인은 그대로입니다.

클라이언트가 다시 인가를 요청하면 사용자는 인가 화면에서 다시 결정합니다. `--skip-consent`로 등록한 클라이언트는 다시 화면 없이 수락합니다.

승인과 철회는 인가 서비스의 로그에 한 줄씩 남습니다([계정 접근 기록](../reference/logs.md#계정-접근-기록)).

## 계정 확인

인가 서비스는 수락하기 전에 Kratos에서 계정을 조회합니다. 계정이 없거나 비활성화되어 있으면(`state`가 `active`가 아님) 수락하지 않고 거부하며, 클라이언트는 `redirect_uri`에서 `error=access_denied`를 받습니다. 화면 없는 수락과 인가 화면의 수락에 모두 적용됩니다.

URL `client_id` 클라이언트의 인가 요청은 subject가 게스트이면 거부하며, 클라이언트는 `redirect_uri`에서 `error=access_denied`를 받습니다([URL client_id 클라이언트의 인가](second-factor.md#url-client_id-클라이언트의-인가)). 다른 클라이언트의 인가는 게스트도 이전과 같습니다.

비활성화된 계정의 세션은 Kratos가 인정하지 않으므로, 인가 화면의 두 요청은 계정이 비활성화된 뒤에는 403(`consent_forbidden`)으로 응답합니다.

## 토큰 갱신

인가 서비스는 Hydra가 리프레시 토큰을 갱신할 때 호출하는 훅도 처리합니다. 갱신할 때마다 Kratos에서 계정을 조회해 클레임을 다시 정하고(인가 때 `schema_id`만 담은 토큰은 갱신해도 `schema_id`만 담습니다), 계정이 없거나 비활성화되어 있으면 갱신을 거부합니다([갱신 시 계정 확인](clients.md#갱신-시-계정-확인)). 이 훅은 네트워크 네임스페이스 안에서만 호출할 수 있으며 Envoy는 전달하지 않습니다.

## 로그아웃 요청

클라이언트가 브라우저를 Hydra의 로그아웃 엔드포인트로 보내면 Hydra는 로그아웃 요청을 만들고 브라우저를 `/consent/logout`으로 보냅니다. 주소에 `logout_challenge`가 붙습니다.

등록한 클라이언트가 `id_token_hint`로 시작한 요청은 화면 없이 수락하고 브라우저를 Hydra로 보냅니다. Hydra는 로그인 세션을 지우고 브라우저를 `post_logout_redirect_uri`로 보냅니다([로그아웃](clients.md#로그아웃)).

[URL client_id](client-id-metadata.md) 클라이언트가 `id_token_hint`로 시작한 요청은 매번 인가 화면에서 사용자가 결정합니다([로그아웃 확인](#로그아웃-확인)).

`id_token_hint` 없이 시작한 요청은 사용자의 확인이 필요하므로 거부하고 400(`id_token_hint_required`)으로 응답합니다. Hydra의 로그인 세션은 지워지지 않습니다.

### 로그아웃 확인

인가 서비스는 URL `client_id` 클라이언트의 로그아웃 요청을 받으면 브라우저를 `CONSENT_UI_URL`로 보냅니다. 주소에는 `consent_challenge` 대신 `logout_challenge`가 붙습니다.

`CONSENT_UI_URL`이 비어 있으면 로그아웃 요청을 거부하고 403(`logout_not_allowed`)으로 응답합니다.

인가 화면은 다음 두 요청을 사용합니다. 두 요청 모두 로그인한 사용자의 Kratos 세션(쿠키 또는 `X-Session-Token`)이 필요하고, 그 세션의 계정이 로그아웃 요청의 사용자와 같아야 합니다. 2단계 인증을 거친 세션이 아니어도 됩니다. 2단계 인증을 등록한 회원이 1단계만 마친 세션은 세션이 없는 것과 같습니다.

| 요청 | 응답 |
| --- | --- |
| `GET /consent/logout/request?logout_challenge=<값>` | 200. `client_id`, `client_name`, `client_id_metadata` |
| `POST /consent/logout` (JSON `{"logout_challenge": "<값>", "accept": true}`) | 200. `{"redirect_to": "<주소>"}`. 인가 화면은 브라우저를 이 주소로 이동시킵니다 |
| `POST /consent/logout` (JSON `{"logout_challenge": "<값>", "accept": false}`) | 204. 로그인 세션은 그대로입니다. 이동할 주소가 없습니다 |

```json
{
  "client_id": "https://tool.example.net/oauth/client.json",
  "client_name": "",
  "client_id_metadata": {
    "trusted": false,
    "client_id_host": "tool.example.net",
    "declared_name": "예시 도구"
  }
}
```

| 필드 | 값 |
| --- | --- |
| `client_id` | 로그아웃을 시작한 클라이언트의 `client_id` |
| `client_name` | 클라이언트 이름. `trusted`가 `false`이면 빈 문자열입니다 |
| `trusted` | 클라이언트 이름을 보여 주는지. `client_id`가 `CLIENT_ID_METADATA_TRUSTED_CLIENTS`에 있고 문서의 `redirect_uris`에 루프백 주소가 없을 때만 `true`입니다 |
| `client_id_host` | `client_id` 주소의 호스트 |
| `declared_name` | 문서의 `client_name`. 없으면 빈 문자열 |

두 요청은 인가 화면으로 보낸 로그아웃 요청만 다룹니다. 그 밖의 로그아웃 요청에는 404(`invalid_logout_challenge`)로 응답합니다.

## 오류 응답

| 상황 | 응답 |
| --- | --- |
| `consent_challenge`가 없음 | 400 `invalid_consent_challenge` |
| Hydra가 인가 요청을 찾지 못함 | Hydra의 상태 코드(알 수 없는 값은 404)와 `invalid_consent_challenge` |
| `logout_challenge`가 없음 | 400 `invalid_logout_challenge` |
| Hydra가 로그아웃 요청을 찾지 못함 | Hydra의 상태 코드(알 수 없는 값은 404, 이미 끝난 로그아웃은 410)와 `invalid_logout_challenge` |
| `id_token_hint` 없이 시작한 로그아웃 요청 | 400 `id_token_hint_required` |
| `CONSENT_UI_URL`이 비어 있을 때 URL `client_id` 클라이언트가 시작한 로그아웃 요청 | 403 `logout_not_allowed` |
| `/consent/logout/request`, `POST /consent/logout`에 인가 화면으로 보내지 않는 로그아웃 요청을 지정함 | 404 `invalid_logout_challenge` |
| `POST /consent`의 본문이 JSON이 아니거나 `consent_challenge`, `accept`가 없거나 `write`가 불리언이 아니거나 `opt_in`이 문자열 목록이 아님 | 400 `invalid_request_body` |
| `POST /consent/logout`의 본문이 JSON이 아니거나 `logout_challenge`, `accept`가 없음 | 400 `invalid_request_body` |
| `DELETE /consent/approvals`의 본문이 JSON이 아니거나 `client_id`가 없거나 빈 문자열임 | 400 `invalid_request_body` |
| 세션이 없거나 세션의 계정이 인가 요청이나 로그아웃 요청의 사용자와 다름 | 403 `consent_forbidden` |
| `/consent/approvals`에 세션이 없음 | 403 `consent_forbidden` |
| URL `client_id` 클라이언트의 인가 요청을 2단계 인증을 거치지 않은 회원의 세션으로 읽거나 수락함(`SECOND_FACTOR_EXEMPT_IDENTITIES`에 적은 회원 제외) | 403 `second_factor_required`([2단계 인증](second-factor.md#url-client_id-클라이언트의-인가)) |
| Hydra나 Kratos에 연결할 수 없거나 제한 시간 초과 | 502 |

인가 서비스가 중단되면 `/health/alive`와 `/health/ready`가 503으로 응답합니다([상태 확인](../flow/request.md#상태-확인)).
