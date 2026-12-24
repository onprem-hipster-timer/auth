# URL client_id

`client_id`가 `https://` 주소인 클라이언트는 Hydra에 미리 등록하지 않고 로그인할 수 있습니다. auth는 그 주소에서 클라이언트 정보 문서(Client ID Metadata Document, [draft-ietf-oauth-client-id-metadata-document](https://datatracker.ietf.org/doc/draft-ietf-oauth-client-id-metadata-document/))를 받아 확인합니다.

이 기능은 기본으로 꺼져 있습니다. 끄면 `https://`로 시작하는 `client_id`도 다른 `client_id`처럼 Hydra에 등록한 클라이언트만 받습니다.

## 켜는 방법

`.env`에 `CLIENT_ID_METADATA_ENABLED=true`를 넣고 배포 디렉터리에서 `docker compose up -d`를 다시 실행합니다. [2단계 인증](second-factor.md)(`SECOND_FACTOR_ENABLED=true`)도 켜야 하며, 켜지 않으면 policy 서비스와 `config`가 실행되지 않습니다. Kubernetes에서는 같은 값을 `auth-env` Secret에 넣고 Pod를 다시 만듭니다.

켜면 Envoy가 토큰 요청(`/oauth2/token`)도 policy 서비스를 거쳐 Hydra로 전달합니다.

문서와 클라이언트의 공개 키는 언제나 `smokescreen` 컨테이너(HTTP CONNECT 프록시)를 거쳐 받습니다. 프록시 주소는 `CLIENT_ID_METADATA_PROXY`로 바꿉니다.

켜면 discovery 문서(`/.well-known/openid-configuration`, `/.well-known/oauth-authorization-server`)의 `client_id_metadata_document_supported`가 `true`입니다.

켜면 Hydra는 사설 IP 주소로 요청하지 않습니다. 인가 서비스의 토큰 갱신 훅과 Kratos 세션을 끝내는 주소는 예외입니다. 직접 등록한 클라이언트의 `jwks_uri`와 백채널 로그아웃 주소도 공인 IP 주소에 있어야 합니다.

켜면 discovery 문서의 `scopes_supported`에 읽기 scope, 쓰기 scope, 선택 scope가 더해집니다([요청할 수 있는 scope](#요청할-수-있는-scope)).

## 문서 주소의 이름 풀이

문서 주소와 `jwks_uri`의 호스트 이름은 기본으로 policy 서비스가 실행되는 환경의 이름 풀이로 풉니다.

`.env`(Kubernetes에서는 `auth-env` Secret)의 `CLIENT_ID_METADATA_RESOLVER`에 DNS over HTTPS([RFC 8484](https://www.rfc-editor.org/rfc/rfc8484)) 주소를 넣으면 문서 주소와 `jwks_uri`의 호스트 이름을 그 주소에만 묻습니다. 시스템의 이름 풀이와 `/etc/hosts`는 쓰지 않습니다.

```
CLIENT_ID_METADATA_RESOLVER=https://dns.quad9.net/dns-query
```

이 값을 넣으면 그 resolver가 사용할 수 있는 주소로 답하지 않은 이름의 문서는 받지 않습니다. 이름을 걸러 내는 resolver를 지정하면 그 resolver가 막은 이름의 `client_id`는 확인하지 못한 인가 요청이 됩니다.

resolver가 `0.0.0.0`이나 `::`로 답한 이름은 400으로 응답합니다. 이름이 없다는 답(NXDOMAIN)이나 주소가 없는 답, resolver의 오류 응답과 시간 초과는 503으로 응답합니다.

resolver 주소의 호스트 이름은 시스템의 이름 풀이로 풉니다. resolver에는 Smokescreen을 거치지 않고 바로 연결하므로, 내부 네트워크의 resolver도 지정할 수 있습니다.

값은 사용자 정보와 프래그먼트가 없는 `https://` 주소여야 합니다. 다른 값이면 policy 서비스와 `config`가 실행되지 않습니다.

이름을 걸러 내는 DNS over HTTPS resolver의 예는 Quad9(`https://dns.quad9.net/dns-query`), DNS4EU의 Protective Resolution(`https://protective.joindns4.eu/dns-query`), Control D의 Malware 필터(`https://freedns.controld.com/p1`)입니다. 걸러 내는 기준은 각 서비스의 문서에 있습니다.

## 클라이언트가 준비할 문서

클라이언트는 `client_id` 주소에서 `application/json`으로 다음 문서를 응답합니다. 문서의 크기와 받는 시간의 상한은 아래 [값](#값)에 있습니다.

```json
{
  "client_id": "https://app.example.com/oauth/client.json",
  "client_name": "예시 앱",
  "grant_types": ["authorization_code", "refresh_token"],
  "response_types": ["code"],
  "token_endpoint_auth_method": "none",
  "redirect_uris": ["https://app.example.com/callback", "http://localhost:3118/callback"]
}
```

`client_id`는 문서 주소와 글자 하나까지 같아야 합니다.

이 클라이언트는 인증 방식과 상관없이 PKCE(`S256`)로 토큰을 받습니다. 직접 등록한 비밀 값 클라이언트에는 적용되지 않습니다([클라이언트 등록](../integrate/registration.md#비밀-값-클라이언트)).

토큰 요청에서 클라이언트를 인증하는 방식은 문서의 `token_endpoint_auth_method`입니다. 이 필드가 없으면 `token_endpoint_auth_methods_supported`에서 정합니다.

| 문서의 필드 | 토큰 요청의 인증 |
| --- | --- |
| `token_endpoint_auth_method`가 `private_key_jwt`나 `none` | 적은 방식 |
| `token_endpoint_auth_methods_supported`만 있고 `private_key_jwt`가 있음 | `private_key_jwt` |
| `token_endpoint_auth_methods_supported`만 있고 `private_key_jwt` 없이 `none`이 있음 | 없음(`none`) |
| 두 필드가 모두 없음 | 없음(`none`) |
| 그 밖의 경우 | 받지 않는 문서입니다 |

`client_secret`이 있거나 비밀 값을 쓰는 방식(`client_secret_basic`, `client_secret_post`, `client_secret_jwt`)을 적은 문서는 받지 않습니다.

두 필드를 함께 적으면 `token_endpoint_auth_method`의 값이 `token_endpoint_auth_methods_supported`에도 있어야 합니다.

### private_key_jwt 문서

`private_key_jwt`를 쓰는 클라이언트는 공개 키를 `jwks_uri`에 게시합니다.

```json
{
  "client_id": "https://app.example.com/oauth/client.json",
  "client_name": "예시 앱",
  "token_endpoint_auth_method": "private_key_jwt",
  "token_endpoint_auth_signing_alg": "ES256",
  "jwks_uri": "https://app.example.com/oauth/jwks.json",
  "redirect_uris": ["https://app.example.com/callback"]
}
```

| 필드 | 값 |
| --- | --- |
| `jwks_uri` | 필수. 공개된 호스트 이름의 `https://` 주소. 호스트는 `client_id`와 달라도 되고, 포트와 쿼리를 쓸 수 있습니다. IP 주소, 사용자 정보, 프래그먼트, 문서 주소에서 [받지 않는 접미사](#값)로 끝나는 호스트는 받지 않습니다 |
| `token_endpoint_auth_signing_alg` | 선택. 클라이언트가 서명에 쓰는 알고리즘. 없으면 Hydra의 기본값(`RS256`)입니다 |

키를 문서에 직접 담는 `jwks`는 `private_key_jwt`에 쓰지 않습니다.

토큰 요청에는 `client_assertion_type`과 `client_assertion`을 담습니다([RFC 7523](https://www.rfc-editor.org/rfc/rfc7523)).

#### 공개 키의 조건

`jwks_uri`는 JSON Web Key Set([RFC 7517](https://www.rfc-editor.org/rfc/rfc7517))으로 응답합니다.

auth는 문서를 새로 받을 때마다 `jwks_uri`에서 키를 받아 Hydra 클라이언트에 넣습니다. Hydra는 `jwks_uri`로 요청하지 않습니다.

등록하는 키는 `use`가 `sig`인 다음 공개 키입니다.

| `kty` | 조건 |
| --- | --- |
| `RSA` | 모듈러스(`n`)는 홀수이고, 길이가 아래 [값](#값)의 범위 안입니다. 공개 지수(`e`)는 3 이상 2<sup>31</sup> 미만의 홀수입니다 |
| `EC` | `crv`가 `P-256`, `P-384`, `P-521` 중 하나입니다. 좌표(`x`, `y`)는 곡선이 정한 길이이고 곡선 위의 점입니다 |

조건에 맞지 않는 키는 건너뜁니다. Ed25519 키처럼 등록하지 않는 키를 함께 게시해도 됩니다.

등록할 키가 하나도 없는 키 집합은 받지 않습니다.

개인 키의 값(`d`, `p`, `q`, `dp`, `dq`, `qi`, `oth`)이나 대칭 키(`kty`가 `oct`이거나 `k`가 있는 키)가 하나라도 있으면 키 집합 전체를 받지 않습니다.

키의 수와 응답의 크기는 아래 [값](#값)의 상한까지입니다. 건너뛰는 키도 수에 셉니다.

Hydra에는 `kty`, `kid`, `use`, `alg`와 위 표의 공개 값만 넣습니다. `x5c` 같은 다른 필드는 쓰지 않습니다.

#### 키 교체

바꾼 키는 문서와 키를 [다시 받을 때](#문서를-다시-받는-시점) 반영됩니다. 문서를 고칠 필요는 없습니다.

`Cache-Control`에 따라 1분에서 10분이 걸립니다. 새 키를 먼저 게시하고, 이 시간이 지난 뒤 새 키로 서명합니다.

이전 키는 새 키로 서명하기 시작한 뒤에 키 집합에서 뺍니다.

### redirect URI

`redirect_uris`에는 `https` 주소와 루프백 `http` 주소(`127.0.0.1`, `[::1]`, `localhost`)를 적을 수 있습니다.

### 로그아웃 후 주소

로그아웃을 마친 브라우저가 클라이언트로 돌아오게 하려면 `post_logout_redirect_uris`에 주소를 적습니다.

```json
{
  "redirect_uris": ["https://app.example.com/callback"],
  "post_logout_redirect_uris": ["https://app.example.com/signed-out"]
}
```

`https` 주소이고 호스트와 포트가 `redirect_uris`의 `https` 주소 중 하나와 같아야 합니다. 조건에 맞지 않는 주소는 등록하지 않으며, 나머지 문서는 그대로 씁니다.

루프백 주소는 등록하지 않습니다.

로그아웃 요청의 `post_logout_redirect_uri`는 적은 주소와 글자 하나까지 같아야 합니다([로그아웃](clients.md#로그아웃)).

## 문서 주소의 모양

`client_id`가 아래 모양이 아니면 auth는 이름 풀이와 연결 없이 400으로 응답합니다. 주소는 정규화하지 않고 받은 글자 그대로 확인합니다.

- `https://`로 시작합니다.
- 길이는 아래 [값](#값)의 최대 길이까지입니다.
- 사용자 정보(`user@`), 쿼리(`?`), 프래그먼트(`#`), 포트가 없습니다. 뒤가 빈 `?`, `#`, `:`도 받지 않습니다.
- 주소에 공백, 제어 문자, 역슬래시(`\`)가 없습니다.
- 호스트는 소문자 ASCII 글자, 숫자, 하이픈(`-`)으로 된 라벨 둘 이상입니다. 국제화 도메인 이름은 `xn--`로 시작하는 표기로 적습니다.
- 라벨은 하이픈으로 시작하거나 끝나지 않습니다.
- 호스트의 길이, 라벨 수, 라벨 하나의 길이는 아래 [값](#값)의 상한까지입니다.
- IP 주소 호스트와 마지막 라벨이 수(10진수, `0x`로 시작하는 16진수)인 호스트는 받지 않습니다.
- 아래 [값](#값)의 받지 않는 접미사로 끝나는 호스트는 받지 않습니다.
- 경로가 있습니다. 경로가 `/`뿐인 주소는 받지 않습니다.
- 경로에 `.`, `..` 세그먼트가 없습니다.
- 경로에 퍼센트 인코딩으로 적은 `/`(`%2F`), `\`(`%5C`), `.`(`%2E`), `%`(`%25`), 제어 문자가 없습니다. `%2f`처럼 소문자로 적어도 같습니다.
- 경로의 ASCII가 아닌 글자와 URL에 그대로 쓸 수 없는 글자(`"`, `{`, `|` 등)는 퍼센트 인코딩으로 적습니다.

`client_id`가 auth의 issuer(`AUTH_PUBLIC_URL` 뒤에 `/`를 붙인 값)와 같으면 이름 풀이와 연결 없이 400으로 응답합니다. `client_id`가 [`CLIENT_ID_METADATA_RESOURCES`](#resource)의 값 중 하나와 같을 때도 마찬가지입니다. 호스트가 같아도 경로가 다른 `client_id`는 받습니다.

## 연결하지 않는 주소

auth는 문서 주소와 `jwks_uri`의 호스트 이름을 풀고, 받은 IP 주소를 하나씩 확인합니다. 이름을 푸는 곳은 [문서 주소의 이름 풀이](#문서-주소의-이름-풀이)에 있습니다.

아래 표의 대역에 드는 주소에는 연결하지 않습니다. IANA의 [IPv4](https://www.iana.org/assignments/iana-ipv4-special-registry/), [IPv6](https://www.iana.org/assignments/iana-ipv6-special-registry/) Special-Purpose Address Registry에 있는 모든 대역과 멀티캐스트, 예약 대역입니다. Registry에서 전역으로 도달할 수 있다고 표시한 대역도 포함합니다.

{% include-markdown "../_generated/client-id-refused-ranges.md" %}

IPv6는 `2000::/3` 안의 주소에만 연결합니다.

IPv4를 담은 IPv6 주소(`::ffff:0:0/96`)는 그 IPv4 주소로 확인하고, 그 IPv4 주소로 연결합니다.

영역(zone)이 붙은 IPv6 주소에는 연결하지 않습니다.

문서 주소에는 아래 [값](#값)의 포트로만 연결합니다. `jwks_uri`에는 주소에 적은 포트로 연결하고, 포트가 없으면 같은 값을 씁니다.

연결할 수 있는 주소가 여럿이면 이름 풀이 결과의 순서대로 하나씩 시도합니다. 시도하는 주소 수의 상한은 아래 [값](#값)에 있고, 연결하지 않는 주소는 이 수에 세지 않습니다.

Smokescreen을 거쳐 연결하지 못한 주소는 다음 주소로 넘어갑니다. TLS 연결에 실패하면 다른 주소를 시도하지 않습니다.

Smokescreen도 같은 대역에 연결하지 않습니다([Smokescreen 이미지](../reference/containers.md#smokescreen-이미지)).

연결할 수 있는 주소가 없거나 Smokescreen이 시도한 주소를 모두 거절하면 400으로 응답합니다.

이름을 풀지 못했거나 연결할 수 있는 주소에 연결하지 못하면 503으로 응답합니다. 응답 본문은 [확인하지 못한 인가 요청](#확인하지-못한-인가-요청)에 있습니다.

## 문서 요청

auth는 문서 주소로 GET 요청을 한 번 보냅니다. 요청 주소는 `client_id` 글자 그대로입니다.

`Host` 외에는 `Accept` 헤더(`application/json`)와 `User-Agent` 헤더(`client-id-metadata-fetcher`)만 보냅니다. 쿠키와 인증 정보는 보내지 않습니다.

TLS 1.2 이상으로 연결하고, 서버 인증서를 문서 주소의 호스트 이름으로 확인합니다. 인증서를 확인하지 못하면 503으로 응답합니다.

redirect는 따라가지 않습니다. 문서 주소가 3xx로 답하면 400으로 응답합니다.

문서 주소가 200으로 답한 문서만 받습니다. 5xx로 답하면 503, 그 밖의 상태로 답하면 400으로 응답합니다.

`Content-Type` 헤더가 하나이고 `application/json`이나 `application/<이름>+json`인 문서만 받습니다. 그 밖의 문서는 400으로 응답합니다.

`jwks_uri`에도 같은 조건으로 요청합니다. 요청 주소는 문서에 적은 `jwks_uri` 글자 그대로입니다.

## 인가 요청

인가 요청과 토큰 요청은 [클라이언트와 토큰](clients.md#인가-요청과-토큰-요청)과 같습니다. `client_id`에 문서 주소를 넣고, `redirect_uri`는 하나만 보냅니다.

`redirect_uri`는 문서의 `redirect_uris` 중 하나와 글자 그대로 같아야 합니다.

루프백 `http` 주소는 포트만 달라도 받습니다. 호스트는 문서에 적은 표기(`127.0.0.1`, `[::1]`, `localhost`)와 같아야 합니다.

인가 응답은 클라이언트가 보낸 `redirect_uri`의 표기 그대로 돌아옵니다. 토큰 요청에도 같은 `redirect_uri`를 보냅니다.

루프백 `redirect_uri`를 `localhost`나 `[::1]`로 적은 인가 요청은 `response_mode`를 `query`나 `fragment`로만 보낼 수 있습니다.

인가 요청은 쿼리 문자열로만 보냅니다. 문서 주소를 `client_id`로 담은 POST 인가 요청은 받지 않습니다.

`request`나 `request_uri` 매개변수가 있는 인가 요청은 받지 않습니다. 매개변수는 모두 쿼리 문자열에 직접 담습니다.

`prompt`는 바꾸지 않고 Hydra로 넘깁니다. Hydra는 브라우저에 기억한 로그인이 있으면 로그인 화면 없이 그 로그인을 씁니다. 새로 로그인받으려는 클라이언트는 `prompt=login`이나 `max_age`를 보냅니다([OpenID Connect Core 1.0 3.1.2.1](https://openid.net/specs/openid-connect-core-1_0.html#AuthRequest)).

요청 제한을 켜 두었으면(`RATE_LIMIT_ENABLED`) Envoy가 인가 엔드포인트(`/oauth2/auth`)의 요청을 클라이언트 주소마다 셉니다. 허용 횟수는 [요청 제한](rate-limits.md)의 클라이언트 IP 제한과 같고, Kratos로 가는 요청과 함께 셉니다.

로그인 한 번에 인가 엔드포인트 요청은 세 번입니다. 처음 요청, 로그인 뒤 요청, 인가 화면 뒤 요청을 모두 셉니다.

## 요청할 수 있는 scope

URL `client_id` 클라이언트가 요청할 수 있는 scope는 다음과 같습니다.

| scope | 이름 | 주는 조건 |
| --- | --- | --- |
| 읽기 | `CLIENT_ID_METADATA_READ_SCOPE`(기본값 `mcp:read`) | 사용자가 인가 화면에서 허용하면 줍니다 |
| 쓰기 | `CLIENT_ID_METADATA_WRITE_SCOPE`(기본값 `mcp:write`) | 사용자가 인가 화면에서 쓰기를 켜고 허용했을 때만 줍니다 |
| 선택 | `CLIENT_ID_METADATA_OPT_IN_SCOPES`(쉼표로 구분, 기본값 없음) | 사용자가 인가 화면에서 그 scope를 켜고 허용했을 때만 줍니다 |
| 리프레시 토큰 | `offline_access`, `offline` | 사용자가 허용하면 줍니다 |
| ID 토큰 | `openid` | 사용자가 허용하면 줍니다 |

준 scope만 액세스 토큰의 `scope`와 `scp`에 들어갑니다. 액세스 토큰에는 계정의 이메일 주소와 이름이 들어가지 않습니다([토큰 클레임](clients.md#토큰-클레임)). 리프레시 토큰으로 갱신한 액세스 토큰의 `scope`와 `scp`도 처음과 같습니다.

리프레시 토큰은 `offline_access`나 `offline`을 요청한 인가에만 발급됩니다.

ID 토큰은 `openid`를 요청한 인가에만 발급됩니다. ID 토큰에도 계정의 이메일 주소와 이름이 들어가지 않습니다.

읽기, 쓰기, 선택 scope 중 줄 것이 하나도 없으면 사용자가 허용해도 `access_denied`로 거부됩니다. `openid`, `offline_access`, `offline`만으로는 토큰을 받지 못합니다.

이 밖의 scope를 요청하면 Hydra가 `redirect_uri`로 `error=invalid_scope`를 보냅니다.

선택 scope는 scope마다 따로 켭니다. 쓰기를 켰는지와도 상관이 없습니다.

쓰기를 켜지 않고 허용한 클라이언트가 쓰기 scope를 받으려면 쓰기 scope를 담아 인가 요청을 다시 보냅니다. 사용자는 인가 화면에서 다시 결정합니다. 선택 scope도 같습니다.

선택 scope를 더하거나 바꾸면 config, policy 서비스, 인가 서비스를 새 값으로 다시 시작합니다. 리소스 서버는 그 뒤에 새 scope를 요구합니다.

discovery 문서의 `scopes_supported`에는 Hydra가 언제나 넣는 `offline_access`, `offline`, `openid` 뒤에 읽기 scope, 쓰기 scope, 선택 scope가 있습니다.

## resource

URL `client_id` 클라이언트의 인가 요청에는 토큰을 쓸 리소스 서버를 `resource` 매개변수([RFC 8707](https://www.rfc-editor.org/rfc/rfc8707))로 하나 이상 담습니다.

이 클라이언트가 지정할 수 있는 값은 `.env`(Kubernetes에서는 `auth-env` Secret)의 `CLIENT_ID_METADATA_RESOURCES`에 쉼표로 구분해 적습니다.

```
CLIENT_ID_METADATA_RESOURCES=https://mcp.example.com/mcp
```

값은 리소스 서버가 보호된 리소스 메타데이터([RFC 9728](https://www.rfc-editor.org/rfc/rfc9728))의 `resource`로 공개하는 값과 글자 하나까지 같아야 합니다. 대소문자나 끝의 `/`가 다르면 다른 값입니다. 경로가 없는 값(`https://mcp.example.com`)은 클라이언트가 끝에 `/`를 붙여 보내도 같은 값으로 봅니다([RFC 3986 6.2.3](https://www.rfc-editor.org/rfc/rfc3986#section-6.2.3)). 액세스 토큰의 `aud`에는 이 목록에 적은 값이 들어갑니다.

| 인가 요청 | 결과 |
| --- | --- |
| 목록에 있는 `resource`만 지정 | 지정한 값이 액세스 토큰의 `aud`가 됩니다. 리프레시 토큰으로 갱신한 액세스 토큰의 `aud`도 같습니다 |
| `resource` 없음 | 인가 화면 없이 `redirect_uri`로 `error=invalid_target`을 보냅니다 |
| 목록에 없는 `resource`가 하나라도 있음 | 인가 화면 없이 `redirect_uri`로 `error=invalid_target`을 보냅니다 |

`CLIENT_ID_METADATA_RESOURCES`를 비워 두면 URL `client_id` 클라이언트의 인가 요청은 모두 `invalid_target`으로 거부됩니다.

값은 프래그먼트가 없는 `https://` 절대 주소여야 합니다. 다른 값이면 policy 서비스와 `config`가 실행되지 않습니다.

## 인가 화면

URL `client_id` 클라이언트의 인가는 2단계 인증을 거친 회원의 세션에서만 수락됩니다([2단계 인증](second-factor.md#url-client_id-클라이언트의-인가)).

URL `client_id` 클라이언트의 인가 요청은 이전에 허용했어도 언제나 인가 화면을 거칩니다. `CONSENT_UI_URL`이 비어 있으면 `access_denied`로 거부됩니다.

인가 서비스는 인가 화면에 클라이언트의 정보와 요청한 권한을 알립니다. 응답 형식은 [인가](consent.md#url-client_id-클라이언트의-값)에 있습니다.

### 이름을 보여 주는 클라이언트

`.env`(Kubernetes에서는 `auth-env` Secret)의 `CLIENT_ID_METADATA_TRUSTED_CLIENTS`에 적은 클라이언트의 인가 화면에는 문서의 `client_name`이 클라이언트 이름으로 보입니다. 여러 클라이언트는 쉼표로 구분합니다.

```
CLIENT_ID_METADATA_TRUSTED_CLIENTS=https://app.example.com/oauth/client.json,https://tool.example.net/client.json
```

`client_id`와 글자 하나까지 같은 항목만 맞습니다. 같은 호스트의 다른 문서는 목록에 없는 클라이언트입니다.

목록에 없는 클라이언트의 인가 화면에는 이름 대신 `client_id`의 호스트와 확인되지 않은 앱이라는 안내가 보입니다. 문서의 `client_name`은 앱이 밝힌 이름으로 따로 보입니다.

루프백 `redirect_uri`로 온 인가 요청에는 목록에 있는 클라이언트도 이름 대신 `client_id`의 호스트가 보입니다.

목록에 있는 클라이언트의 문서와 키 집합은 모든 클라이언트를 합친 1분 상한에 세지 않고, 그 상한에 닿았어도 받습니다. 등록 가능 도메인마다의 상한은 같습니다.

### 이동할 주소

인가 화면에는 언제나 `redirect_uri`의 호스트가 보입니다. 루프백 `redirect_uri`이면 이 기기에서 실행 중인 앱이 로그인 결과를 받는다는 안내도 보입니다.

### 최근 등록된 도메인

`CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER`에 최근 등록된 도메인에는 주소로 답하지 않는 DNS over HTTPS([RFC 8484](https://www.rfc-editor.org/rfc/rfc8484)) resolver의 주소를 넣으면, auth는 문서를 새로 받을 때마다 `client_id`의 호스트를 그 resolver에 A, AAAA로 묻습니다.

```
CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER=https://dns.example.net/dns-query
```

이 resolver가 사용할 수 있는 주소로 답하지 않으면(이름이 없다는 답, 주소가 없는 답, `0.0.0.0`, `::`) 인가 화면에 최근 등록된 도메인이라는 안내가 보입니다.

묻는 이름은 문서를 받을 때 주소를 얻은 호스트 이름 그대로입니다. `client_id`가 `https://app.example.com/...`이면 `app.example.com`을 묻고, `example.com`에 주소가 없어도 안내하지 않습니다.

이 resolver에 묻지 못하면(시간 초과, 오류 응답) 안내 없이 인가 화면을 보입니다. 이 확인은 인가 요청을 막지 않습니다.

결과는 기억한 문서를 다시 쓰는 동안 그대로 씁니다. 묻는 수는 [새로 받는 문서 수의 상한](#새로-받는-문서-수의-상한)에 세지 않습니다.

resolver 주소의 호스트 이름은 시스템의 이름 풀이로 풀고, 요청은 Smokescreen을 거치지 않습니다. 값은 `CLIENT_ID_METADATA_RESOLVER`와 같이 사용자 정보와 프래그먼트가 없는 `https://` 주소여야 합니다.

### 승인 철회

사용자는 연결된 앱 화면에서 이 클라이언트의 승인을 보고 철회할 수 있습니다([승인한 클라이언트](consent.md#승인한-클라이언트)). 철회하면 이 클라이언트가 받은 리프레시 토큰은 더 이상 갱신되지 않습니다.

## 확인하지 못한 인가 요청

문서나 `jwks_uri`의 키를 받지 못했거나, 받지 않는 문서나 키 집합이거나, `redirect_uri`가 문서에 없거나, `private_key_jwt` 클라이언트의 인가 요청에 `code_challenge`가 없으면 auth가 클라이언트의 `redirect_uri`로 보내지 않고 바로 응답합니다. 본문은 까닭과 상관없이 같습니다.

| 상태 | 본문 | 경우 |
| --- | --- | --- |
| 503 | `{"error":{"id":"invalid_client","code":503,"status":"Service Unavailable","reason":"클라이언트를 확인할 수 없습니다."}}` | 문서 주소, `jwks_uri`, Hydra에 연결하지 못했거나 시간 안에 응답이 없을 때, 5xx 응답, 1분 동안 새로 받은 문서와 키 집합의 수가 아래 [값](#값)의 상한(모든 클라이언트 합계 또는 등록 가능 도메인마다)에 닿았을 때 |
| 400 | `{"error":{"id":"invalid_client","code":400,"status":"Bad Request","reason":"클라이언트를 확인할 수 없습니다."}}` | 그 밖의 경우 |

까닭은 policy 서비스 로그의 `client_id 문서로 확인하지 못한 인가 요청` 줄에 남습니다.

## Hydra의 클라이언트

auth는 확인한 문서와 같은 클라이언트를 Hydra에 만들고, 문서가 바뀌면 고칩니다. Hydra 클라이언트의 `owner`는 `client-id-metadata-document`입니다.

Hydra 클라이언트의 토큰 엔드포인트 인증 방식과 서명 알고리즘은 문서에서 정한 값입니다([클라이언트가 준비할 문서](#클라이언트가-준비할-문서)).

`private_key_jwt` 클라이언트의 `jwks`에는 `jwks_uri`에서 받은 [공개 키](#공개-키의-조건)가 있습니다. Hydra 클라이언트의 `jwks_uri`는 비어 있습니다.

Hydra 클라이언트의 `scope`는 읽기 scope, 쓰기 scope, 선택 scope, `offline_access`, `offline`, `openid`입니다. `audience`는 `CLIENT_ID_METADATA_RESOURCES`의 값입니다. 이 값들을 바꾸면 다음에 문서를 새로 받을 때 고칩니다.

Hydra 클라이언트의 `metadata.new_domain`에는 [최근 등록된 도메인](#최근-등록된-도메인)을 물은 결과(`yes`, `no`, 묻지 않았거나 묻지 못했으면 `unknown`)가 있습니다.

`owner`가 다른 클라이언트는 고치지 않습니다. 기능을 켜기 전에 `https://`로 시작하는 id로 직접 등록한 클라이언트가 있으면 그 `client_id`의 인가 요청은 400으로 응답합니다.

루프백 redirect URI는 Hydra 클라이언트에 포트 없이 `127.0.0.1` 표기로 등록됩니다. auth는 `localhost`, `[::1]` 표기의 인가 요청과 토큰 요청을 Hydra에 `127.0.0.1` 표기로 넘기고, 인가 응답을 원래 표기로 되돌립니다.

이 표기를 기억하려고 auth는 Hydra로 넘기는 인가 요청에 `loopback_redirect_host` 매개변수를 더합니다. Hydra 로그인 요청의 `request_url`에도 이 매개변수가 있습니다.

`loopback_redirect_host`가 있는 인가 요청은 `127.0.0.1` 표기의 `redirect_uri`를 이 매개변수의 표기로 되돌린 주소를 문서의 `redirect_uris`와 비교합니다. 되돌릴 수 없거나 문서에 없는 주소이면 받지 않습니다.

auth는 문서와 키를 받은 뒤 마지막으로 맞춘 값과 같으면 Hydra를 부르지 않습니다.

## 문서를 다시 받는 시점

받은 문서는 응답의 `Cache-Control` `max-age` 동안 다시 씁니다.

`max-age`가 없거나 아래 [값](#값)의 최소 시간보다 짧으면 최소 시간 동안 다시 씁니다. `no-store`, `no-cache`가 있어도 같습니다.

`max-age`가 아래 값의 최대 시간보다 길어도 최대 시간이 지나면 다시 받습니다.

`private_key_jwt` 클라이언트의 문서는 문서와 키 집합의 `max-age` 중 작은 값을 씁니다. 다시 받을 때는 문서와 키 집합을 함께 받습니다.

받지 못했거나 받지 않는 문서와 키 집합은 기억하지 않습니다. 다음 인가 요청에서 다시 받습니다.

다시 쓰는 시간이 지나면 인가 요청과 토큰 요청에서 문서를 다시 받습니다. 리프레시 토큰만 쓰는 클라이언트도 바뀐 키와 서명 알고리즘이 반영됩니다.

토큰 요청에서 문서나 키를 받지 못하면 마지막으로 확인한 값으로 토큰 요청을 계속 처리하고, 1분 동안은 토큰 요청에서 문서를 다시 받지 않습니다. 까닭은 policy 서비스 로그의 `토큰 요청에서 문서로 맞추지 못한 클라이언트` 줄에 남습니다.

## 새로 받는 문서 수의 상한

1분 동안 새로 받는 문서와 키 집합을 합친 수에는 상한이 둘 있습니다. 모든 클라이언트를 합친 상한과 등록 가능 도메인마다의 상한입니다. 값은 아래 [값](#값)에 있습니다.

등록 가능 도메인은 [Public Suffix List](https://publicsuffix.org/)의 공개 접미사에 라벨 하나를 더한 이름입니다. `a.example.com`과 `b.example.com`은 같은 `example.com`으로 셉니다. 키 집합은 `jwks_uri`의 호스트로 셉니다.

등록 가능 도메인의 상한에 닿은 요청은 모든 클라이언트를 합친 수에 세지 않습니다.

`co.uk`처럼 호스트가 공개 접미사 자체인 `client_id`는 문서를 받지 않고 400으로 응답합니다.

기억한 문서를 다시 쓰는 요청은 세지 않습니다.

문서를 바꾸면 기억한 문서가 만료된 뒤의 인가 요청부터 바뀐 문서를 씁니다. 이미 발급한 토큰과 리프레시 토큰은 그대로입니다.

## 쓰지 않는 클라이언트 정리

auth는 Hydra에 만든 클라이언트를 지우지 않습니다.

만든 클라이언트는 Hydra 관리 API의 `GET /admin/clients?owner=client-id-metadata-document`로 찾습니다.

지우는 명령은 [클라이언트 등록](../integrate/registration.md)의 `hydra` 셸 함수로 실행합니다.

```bash
hydra delete client -e http://127.0.0.1:4445 "https://app.example.com/oauth/client.json"
```

지운 클라이언트는 그 `client_id`의 다음 인가 요청에서 문서를 다시 받을 때 새로 만들어집니다.

## 값

{% include-markdown "../_generated/client-id-metadata.md" %}
