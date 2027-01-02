# URL client_id

`client_id`가 `https://` 주소인 클라이언트는 Hydra에 미리 등록하지 않고 로그인할 수 있습니다. auth는 그 주소에서 클라이언트 정보 문서(Client ID Metadata Document, [draft-ietf-oauth-client-id-metadata-document](https://datatracker.ietf.org/doc/draft-ietf-oauth-client-id-metadata-document/))를 받아 확인합니다.

이 기능은 기본으로 꺼져 있습니다. 끄면 `https://`로 시작하는 `client_id`도 다른 `client_id`처럼 Hydra에 등록한 클라이언트만 받습니다.

## 켜는 방법

`.env`에 `CLIENT_ID_METADATA_ENABLED=true`를 넣고 배포 디렉터리에서 `docker compose up -d`를 다시 실행합니다. [2단계 인증](second-factor.md)(`SECOND_FACTOR_ENABLED=true`)도 켜야 하며, 켜지 않으면 policy 서비스와 `config`가 실행되지 않습니다. Kubernetes에서는 같은 값을 `auth-env` Secret에 넣고 Pod를 다시 만듭니다.

켜면 Envoy가 토큰 요청(`/oauth2/token`)도 policy 서비스를 거쳐 Hydra로 전달합니다.

문서와 `private_key_jwt` 클라이언트의 키는 언제나 Envoy의 클라이언트 정보 리스너와 HTTP CONNECT 프록시를 거쳐 받습니다. 기본 프록시는 `smokescreen` 컨테이너입니다.

프록시 주소는 `CLIENT_ID_METADATA_PROXY`로 바꿉니다. 다른 프록시를 지정하면 이름 풀이와 [연결하지 않는 주소](#연결하지-않는-주소)는 그 프록시의 설정이 정합니다.

켜면 discovery 문서(`/.well-known/openid-configuration`, `/.well-known/oauth-authorization-server`)의 `client_id_metadata_document_supported`가 `true`입니다.

켜면 discovery 문서의 `scopes_supported`에 읽기 scope, 쓰기 scope, 선택 scope가 더해집니다([요청할 수 있는 scope](#요청할-수-있는-scope)).

## 문서 주소의 이름 풀이

문서 주소와 `jwks_uri`의 호스트 이름은 Smokescreen이 연결할 때 풉니다. 기본으로 `smokescreen` 컨테이너의 시스템 이름 풀이를 씁니다.

`.env`(Kubernetes에서는 `auth-env` Secret)의 `CLIENT_ID_METADATA_RESOLVER`에 DNS over HTTPS([RFC 8484](https://www.rfc-editor.org/rfc/rfc8484)) 주소를 넣으면 두 호스트 이름을 그 주소에만 묻고, 답한 주소로만 연결합니다.

```
CLIENT_ID_METADATA_RESOLVER=https://dns.quad9.net/dns-query
```

Smokescreen은 DNS 질의를 policy 서비스로 보내고, policy 서비스는 그 질의를 Envoy의 DNS over HTTPS 리스너를 거쳐 resolver에 그대로 전달합니다.

`smokescreen` 컨테이너의 `/etc/hosts`에 있는 이름은 resolver에 묻지 않고 그 파일의 주소를 씁니다.

기본 Smokescreen을 쓸 때는 허용한 호스트에만 답하거나, 악성으로 알려진 도메인에 답하지 않는 resolver를 지정하는 것을 권장합니다. 문서 주소와 `jwks_uri`는 클라이언트가 정하므로, 연결할 호스트를 거르는 기준은 이 resolver와 [연결하지 않는 주소](#연결하지-않는-주소)입니다.

| `CLIENT_ID_METADATA_RESOLVER` | 문서와 `private_key_jwt` 클라이언트의 키를 받으려고 연결하는 호스트 |
| --- | --- |
| 걸러 내는 resolver | resolver가 주소를 답한 공개 호스트 |
| 비워 둠 | 이름이 풀리는 모든 공개 호스트 |

resolver가 막은 이름의 `client_id`는 확인하지 못한 인가 요청이 됩니다. resolver는 이름만 거릅니다. 연결한 호스트의 응답에는 아래 [값](#값)의 크기와 시간 상한이 적용됩니다.

이름을 걸러 내는 DNS over HTTPS resolver의 예는 Quad9(`https://dns.quad9.net/dns-query`), DNS4EU의 Protective Resolution(`https://protective.joindns4.eu/dns-query`), Control D의 Malware 필터(`https://freedns.controld.com/p1`)입니다. 걸러 내는 기준은 각 서비스의 문서에 있습니다.

resolver가 이름이 없다고 답하거나(NXDOMAIN), 주소 없이 답하거나, `0.0.0.0`이나 `::`로 답한 문서 주소는 503으로 응답합니다. resolver의 오류 응답과 시간 초과도 같습니다.

resolver 주소의 호스트 이름은 `envoy` 컨테이너의 시스템 이름 풀이로 풉니다.

Envoy는 Smokescreen을 거치지 않고 resolver에 바로 연결하므로, 내부 네트워크의 resolver도 지정할 수 있습니다.

resolver의 인증서는 `envoy` 컨테이너의 CA 묶음(`/etc/ssl/certs/ca-certificates.crt`)으로 확인합니다. 사설 CA가 서명한 인증서를 쓰는 resolver라면 이 파일에 그 CA가 있어야 합니다.

resolver의 리다이렉트 응답은 따라가지 않습니다. 3초 안에 끝나지 않은 응답과 본문이 4 KiB를 넘는 응답은 오류로 다룹니다.

값은 사용자 정보와 프래그먼트가 없는 `https://` 주소여야 합니다. 다른 값이면 policy 서비스와 `config`가 실행되지 않습니다.

값을 바꾸면 `config`가 Envoy 설정을 새로 만들고 `envoy`가 다시 시작해야 적용됩니다. Docker Compose에서는 배포 디렉터리에서 `docker compose up -d`를 다시 실행합니다.

## 클라이언트가 준비할 문서

클라이언트는 `client_id` 주소에서 `application/json`으로 다음 문서를 응답합니다. 문서의 크기와 받는 시간의 상한은 아래 [값](#값)에 있습니다.

```json
{
  "client_id": "https://app.example.com/oauth/client.json",
  "client_name": "예시 앱",
  "grant_types": ["authorization_code", "refresh_token"],
  "response_types": ["code"],
  "token_endpoint_auth_method": "none",
  "redirect_uris": ["https://app.example.com/callback", "http://127.0.0.1/callback"]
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

ChatGPT의 앱별 클라이언트에는 다른 기준을 적용합니다([ChatGPT 앱별 클라이언트의 등록](#chatgpt-앱별-클라이언트의-등록)).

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
| `jwks_uri` | 필수. 공개된 호스트 이름의 `https://` 주소. 호스트는 `client_id`와 달라도 되고, 포트와 쿼리를 쓸 수 있습니다. IP 주소, 사용자 정보, 프래그먼트는 받지 않습니다 |
| `token_endpoint_auth_signing_alg` | 선택. 클라이언트가 서명에 쓰는 알고리즘. 없으면 Hydra의 기본값(`RS256`)입니다 |

`jwks_uri`에 게시하는 키에는 `"use": "sig"`가 있어야 합니다. Hydra는 이 값이 없는 키로 서명을 확인하지 않고, 그 키로 서명한 토큰 요청은 실패합니다.

키를 문서에 직접 담는 `jwks`는 `private_key_jwt`에 쓰지 않습니다.

토큰 요청에는 `client_assertion_type`과 `client_assertion`을 담습니다([RFC 7523](https://www.rfc-editor.org/rfc/rfc7523)).

`jwks_uri`는 GET 요청에 JWK Set으로 바로 응답해야 합니다. 리다이렉트 응답은 따라가지 않습니다([private_key_jwt 클라이언트의 키](#private_key_jwt-클라이언트의-키)).

키 요청에는 `Accept-Encoding: identity`가 있습니다. 이 헤더를 따르는 서버는 압축 설정을 바꿀 필요가 없습니다. 헤더와 상관없이 압축한 응답은 받지 않습니다.

### redirect URI

`redirect_uris`에는 `https` 주소와 루프백 `http` 주소(`127.0.0.1`, `[::1]`, `localhost`)를 적을 수 있습니다.

실행할 때마다 포트가 바뀌는 앱은 `127.0.0.1`이나 `[::1]` 주소, 또는 포트 없는 `localhost` 주소(`http://localhost/callback`)를 적습니다. 포트를 적은 `localhost` 주소는 인가 요청의 포트도 같아야 합니다([인가 요청](#인가-요청)).

[RFC 8252 8.3](https://www.rfc-editor.org/rfc/rfc8252#section-8.3)은 `localhost`보다 IP 주소를 권합니다.

### 로그아웃 후 주소

로그아웃을 마친 브라우저가 클라이언트로 돌아오게 하려면 `post_logout_redirect_uris`에 주소를 적습니다.

```json
{
  "redirect_uris": ["https://app.example.com/callback"],
  "post_logout_redirect_uris": ["https://app.example.com/signed-out"]
}
```

스킴, 호스트, 포트가 `redirect_uris`의 주소 중 하나와 같아야 합니다.

루프백 주소도 문서에 적은 호스트와 포트로 비교합니다. `redirect_uris`에 `http://127.0.0.1:49152/callback`이 있으면 `http://127.0.0.1:49152/signed-out`은 받고, `http://127.0.0.1/signed-out`은 받지 않습니다.

조건에 맞지 않는 주소가 하나라도 있는 문서의 인가 요청은 400으로 응답합니다([확인하지 못한 인가 요청](#확인하지-못한-인가-요청)).

로그아웃 요청의 `post_logout_redirect_uri`는 적은 주소와 글자 하나까지 같아야 합니다([로그아웃](clients.md#로그아웃)). 루프백 주소의 포트도 같아야 합니다.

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

Smokescreen은 문서 주소나 `jwks_uri`의 호스트 이름을 풀어 받은 IP 주소를 확인하고, 확인한 주소로 연결합니다. 이름을 묻는 곳은 [문서 주소의 이름 풀이](#문서-주소의-이름-풀이)에 있습니다.

아래 표의 대역에 드는 주소에는 연결하지 않습니다. IANA의 [IPv4](https://www.iana.org/assignments/iana-ipv4-special-registry/), [IPv6](https://www.iana.org/assignments/iana-ipv6-special-registry/) Special-Purpose Address Registry에 있는 모든 대역과 멀티캐스트, 예약 대역입니다. Registry에서 전역으로 도달할 수 있다고 표시한 대역도 포함합니다.

{% include-markdown "../_generated/client-id-refused-ranges.md" %}

IPv6는 `2000::/3` 안의 주소에만 연결합니다.

IPv4를 담은 IPv6 주소(`::ffff:0:0/96`)는 그 IPv4 주소로 확인합니다.

Smokescreen이 표와 상관없이 연결하지 않는 주소는 [Smokescreen 이미지](../reference/containers.md#smokescreen-이미지)에 있습니다.

받은 주소가 여럿이면 연결할 수 있는 첫 주소로만 연결합니다. 그 주소에 연결하지 못해도 다른 주소를 시도하지 않습니다.

문서 주소의 이름을 풀지 못했거나, 연결할 수 있는 주소가 없거나, 연결하지 못하면 503으로 응답합니다. 응답 본문은 [확인하지 못한 인가 요청](#확인하지-못한-인가-요청)에 있습니다.

## 문서 요청

policy 서비스는 Envoy의 클라이언트 정보 리스너로 GET 요청을 한 번 보내고, Envoy는 프록시가 연 터널 위에서 문서 주소에 연결합니다. 문서 주소가 받는 경로는 `client_id`에 적은 글자 그대로입니다.

문서 주소가 받는 요청에는 `Host` 외에 `Accept` 헤더(`application/json`), `Accept-Encoding` 헤더(`identity`), `User-Agent` 헤더(`client-id-metadata-fetcher`)만 있습니다. 쿠키와 인증 정보는 보내지 않습니다.

`Accept-Encoding` 헤더와 상관없이 압축한 문서는 400으로 응답합니다.

Envoy는 TLS 1.2 이상으로 연결하고, 서버 인증서를 문서 주소의 호스트 이름으로 확인합니다. 인증서를 확인하지 못하면 503으로 응답합니다.

연결하는 포트는 아래 [값](#값)의 포트 하나뿐입니다.

redirect는 따라가지 않습니다. 문서 주소가 3xx로 답하면 400으로 응답합니다.

문서 주소가 200으로 답한 문서만 받습니다.

문서 주소가 408, 429, 5xx로 답하면 인가 요청에 503으로 응답합니다. 그 밖의 실패 상태에는 400으로 응답합니다.

`Content-Type` 헤더가 하나이고 `application/json`이나 `application/<이름>+json`인 문서만 받습니다. 그 밖의 문서는 400으로 응답합니다.

## 인가 요청

인가 요청과 토큰 요청은 [클라이언트와 토큰](clients.md#인가-요청과-토큰-요청)과 같습니다. `client_id`에 문서 주소를 넣고, `redirect_uri`는 하나만 보냅니다.

`redirect_uri`는 문서의 `redirect_uris` 중 하나와 글자 그대로 같아야 합니다.

`127.0.0.1`과 `[::1]`의 `http` 주소는 포트만 달라도 받습니다([RFC 8252 7.3](https://www.rfc-editor.org/rfc/rfc8252#section-7.3)). 호스트는 문서에 적은 표기와 같아야 합니다.

문서에 포트 없이 적은 `localhost` 주소는 경로가 같으면 어느 포트로 보내도 받습니다. 포트를 적은 `localhost` 주소는 포트까지 같아야 합니다.

문서에 포트 없이 적은 `localhost` 주소에 포트를 붙여 보내는 인가 요청은 `response_mode`를 `query`나 `fragment`로만 보낼 수 있습니다.

`redirect_uri`는 Hydra가 확인합니다. 문서의 주소와 맞지 않으면 브라우저를 클라이언트가 아니라 Hydra의 오류 화면으로 보냅니다. 주소에 `error=invalid_request`가 붙습니다.

인가 응답은 클라이언트가 보낸 `redirect_uri`로 돌아옵니다. 토큰 요청에도 같은 `redirect_uri`를 보냅니다.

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

URL `client_id` 클라이언트의 인가는 2단계 인증을 거친 회원의 세션에서만 수락됩니다([2단계 인증](second-factor.md#url-client_id-클라이언트의-인가)). `SECOND_FACTOR_EXEMPT_IDENTITIES`에 적은 회원에게는 2단계 인증을 요구하지 않습니다([2단계 인증을 요구하지 않는 회원](second-factor.md#2단계-인증을-요구하지-않는-회원)).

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

목록에 있는 클라이언트의 문서는 모든 클라이언트를 합친 1분 상한에 세지 않고, 그 상한에 닿았어도 받습니다. 등록 가능 도메인마다의 상한은 같습니다.

### 이동할 주소

인가 화면에는 언제나 `redirect_uri`의 호스트가 보입니다. 루프백 `redirect_uri`이면 이 기기에서 실행 중인 앱이 로그인 결과를 받는다는 안내도 보입니다.

### 최근 등록된 도메인

`CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER`에 최근 등록된 도메인에는 주소로 답하지 않는 DNS over HTTPS([RFC 8484](https://www.rfc-editor.org/rfc/rfc8484)) resolver의 주소를 넣으면, auth는 문서를 새로 받을 때마다 `client_id`의 호스트를 그 resolver에 A, AAAA로 묻습니다.

```
CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER=https://dns.example.net/dns-query
```

이 resolver가 사용할 수 있는 주소로 답하지 않으면(이름이 없다는 답, 주소가 없는 답, `0.0.0.0`, `::`) 인가 화면에 최근 등록된 도메인이라는 안내가 보입니다.

묻는 이름은 `client_id`의 호스트 이름 그대로입니다. `client_id`가 `https://app.example.com/...`이면 `app.example.com`을 묻고, `example.com`에 주소가 없어도 안내하지 않습니다.

이 resolver에 묻지 못하면(시간 초과, 오류 응답) 안내 없이 인가 화면을 보입니다. 이 확인은 인가 요청을 막지 않습니다.

결과는 기억한 문서를 다시 쓰는 동안 그대로 씁니다. 묻는 수는 [새로 받는 문서 수의 상한](#새로-받는-문서-수의-상한)에 세지 않습니다.

이 resolver에도 `CLIENT_ID_METADATA_RESOLVER`의 resolver와 같은 방법으로 Envoy가 연결합니다([문서 주소의 이름 풀이](#문서-주소의-이름-풀이)).

값은 `CLIENT_ID_METADATA_RESOLVER`와 같이 사용자 정보와 프래그먼트가 없는 `https://` 주소여야 합니다.

### 승인 철회

사용자는 연결된 앱 화면에서 이 클라이언트의 승인을 보고 철회할 수 있습니다([승인한 클라이언트](consent.md#승인한-클라이언트)). 철회하면 이 클라이언트가 받은 리프레시 토큰은 더 이상 갱신되지 않습니다.

## 확인하지 못한 인가 요청

문서를 받지 못했거나, 받지 않는 문서이거나, Hydra가 문서의 값을 클라이언트로 등록하지 않거나, `redirect_uri`가 없거나 여럿이거나, `private_key_jwt` 클라이언트의 인가 요청에 `code_challenge`가 없거나, [`localhost` 주소](#인가-요청)로 받을 수 없는 `response_mode`를 보내면 auth가 클라이언트의 `redirect_uri`로 보내지 않고 바로 응답합니다. 본문은 까닭과 상관없이 같습니다.

| 상태 | 본문 | 경우 |
| --- | --- | --- |
| 503 | `{"error":{"id":"invalid_client","code":503,"status":"Service Unavailable","reason":"클라이언트를 확인할 수 없습니다."}}` | 문서 주소의 이름을 풀지 못했거나, 연결할 수 있는 주소가 없거나, 문서 주소나 Hydra에 연결하지 못했거나 시간 안에 응답이 없을 때, 문서 주소의 408, 429, 5xx 응답, 1분 동안 새로 받은 문서 수가 아래 [값](#값)의 상한(모든 클라이언트 합계 또는 등록 가능 도메인마다)에 닿았을 때 |
| 400 | `{"error":{"id":"invalid_client","code":400,"status":"Bad Request","reason":"클라이언트를 확인할 수 없습니다."}}` | 그 밖의 경우 |

까닭은 policy 서비스 로그의 `client_id 문서로 확인하지 못한 인가 요청` 줄에 남습니다.

기본 Smokescreen을 쓸 때 문서 주소에 연결하지 못한 503은 Smokescreen 로그의 `status_code`로 원인을 구분합니다. `requested_host`에는 호스트 끝에 점과 포트가 붙습니다. `app.example.com`의 문서는 `app.example.com.:443`으로 찾으세요.

| `status_code` | 원인 | 다시 시도 |
| --- | --- | --- |
| 407 | [연결하지 않는 주소](#연결하지-않는-주소)로만 풀림. `decision_reason`에 주소와 대역이 남습니다 | 문서 주소의 DNS 레코드나 resolver의 답이 바뀌기 전에는 같은 응답입니다 |
| 502 | 이름을 풀지 못했거나 연결이 거절됨 | 일시적인 장애일 수 있습니다. 없는 이름이거나 resolver가 막은 이름이면 같은 응답입니다 |
| 504 | 이름 풀이나 연결의 시간 초과 | 일시적인 장애일 수 있습니다 |
| 429 | 동시에 연 연결이 상한에 닿음 | 잠시 뒤 다시 시도합니다 |

## private_key_jwt 클라이언트의 키

Hydra는 토큰 요청의 `client_assertion` 서명을 확인할 때 키를 받습니다.

키 요청은 문서 요청과 같은 Envoy의 클라이언트 정보 리스너와 `CLIENT_ID_METADATA_PROXY`의 프록시를 거쳐 `jwks_uri`의 호스트로 갑니다. Hydra는 `jwks_uri`의 호스트에 직접 연결하지 않습니다.

이름을 묻는 곳과 연결하지 않는 대역은 문서 주소와 같습니다([문서 주소의 이름 풀이](#문서-주소의-이름-풀이), [연결하지 않는 주소](#연결하지-않는-주소)).

Envoy는 프록시가 연 터널 위에서 TLS로 연결하고, 서버 인증서를 `jwks_uri`의 호스트 이름으로 확인합니다. 연결하는 포트는 `jwks_uri`에 적은 포트이고, 없으면 443입니다.

Hydra 클라이언트의 `jwks_uri`에는 문서의 `jwks_uri`에서 `https://`를 뺀 나머지를 리스너 주소 뒤에 붙인 주소가 들어갑니다. 리스너의 주소는 [포트](../reference/limits.md#포트)에 있습니다.

| 문서의 `jwks_uri` | Hydra 클라이언트의 `jwks_uri` |
| --- | --- |
| `https://app.example.com/oauth/jwks.json` | `http://127.0.0.1:8083/app.example.com/oauth/jwks.json` |

Envoy는 GET 요청만 전달합니다. 응답의 `Location` 헤더는 지우므로 Hydra는 리다이렉트를 따라가지 않습니다.

Envoy는 키 요청의 `Accept-Encoding` 헤더를 `identity`로 바꾸고, 응답의 `Content-Encoding`과 `Retry-After` 헤더를 지웁니다. 압축한 응답은 키를 받지 못한 것으로 처리합니다.

키를 받지 못한 토큰 요청에는 Hydra가 500 `server_error`로 응답합니다. 이름을 풀지 못했을 때, 연결할 수 있는 주소가 없을 때, 연결하지 못했을 때, 인증서를 확인하지 못했을 때, 시간 안에 응답이 없을 때, 응답이 압축되어 있거나 크기 상한을 넘을 때입니다. 시간과 크기의 상한은 아래 [값](#값)에 있습니다.

Hydra는 키 요청에 응답을 받지 못했을 때, 응답이 429일 때, 응답이 501이 아닌 5xx일 때 두 번까지 다시 요청합니다. 응답한 쪽이 Envoy이든 `jwks_uri`의 서버이든 같습니다.

`jwks_uri`에 연결할 수 있는지는 인가 요청에서 확인하지 않습니다. 연결할 수 없는 `jwks_uri`를 적은 클라이언트도 등록되고, 토큰 요청에서 실패합니다.

### 키 요청 수의 상한

Envoy가 넘기는 키 요청의 수에는 상한이 둘 있습니다. `jwks_uri`의 호스트와 포트마다의 상한과 모든 클라이언트를 합친 상한입니다. 상한만큼은 연달아 넘기고, 사용한 횟수는 고르게 다시 채웁니다. 값은 아래 [값](#값)에 있습니다.

경로가 달라도 호스트와 포트가 같으면 함께 셉니다. 호스트는 소문자로 바꿔 세고, 포트는 적은 대로 셉니다. 포트를 생략한 주소와 `:443`을 적은 주소는 따로 셉니다.

Hydra가 다시 보내는 키 요청도 셉니다. 토큰 요청 하나가 키를 여러 번 요청할 수 있습니다.

호스트와 포트의 상한에 닿은 요청은 모든 클라이언트를 합친 수에 세지 않습니다.

Hydra가 기억한 키를 쓰는 토큰 요청과 문서 요청은 세지 않습니다.

상한에 닿은 키 요청에는 Envoy가 `Retry-After` 헤더와 함께 429로 응답하고, Hydra는 그 시간만큼 기다린 뒤 다시 요청합니다.

이 상한은 `RATE_LIMIT_ENABLED`와 상관없이 적용됩니다.

### 키를 받지 못한 원인

상한에 닿은 키 요청은 [접근 로그](../reference/logs.md)의 `listener`가 `client_metadata`인 줄에 `status` 429, `response_flags` `RL`로 남습니다.

기본 Smokescreen을 쓸 때 연결하지 못한 키 요청은 문서 주소와 같은 방법으로 구분합니다([확인하지 못한 인가 요청](#확인하지-못한-인가-요청)). `requested_host`의 포트는 `jwks_uri`에 적은 포트이고, 없으면 443입니다.

### 키를 기억하는 시간

Hydra는 받은 키를 1시간 동안 기억합니다.

`client_assertion`의 `kid`가 기억한 키에 없으면 Hydra는 그 토큰 요청에서 키를 다시 받습니다. 새 키는 `jwks_uri`에 게시한 뒤의 첫 토큰 요청부터 쓸 수 있습니다.

`jwks_uri`에서 뺀 키는 Hydra가 기억하는 동안 계속 쓸 수 있습니다.

## Hydra의 클라이언트

auth는 확인한 문서와 같은 클라이언트를 Hydra에 만들고, 문서가 바뀌면 고칩니다. 문서를 더 이상 확인할 수 없으면 지웁니다([문서를 확인하지 못하는 클라이언트](#문서를-확인하지-못하는-클라이언트)). Hydra 클라이언트의 `owner`는 `client-id-metadata-document`입니다.

Hydra 클라이언트의 토큰 엔드포인트 인증 방식과 서명 알고리즘은 문서에서 정한 값입니다([클라이언트가 준비할 문서](#클라이언트가-준비할-문서)).

Hydra 클라이언트의 `jwks_uri`는 문서의 `jwks_uri`를 담은 Envoy 클라이언트 정보 리스너의 주소입니다([private_key_jwt 클라이언트의 키](#private_key_jwt-클라이언트의-키)).

Hydra 클라이언트의 `scope`는 읽기 scope, 쓰기 scope, 선택 scope, `offline_access`, `offline`, `openid`입니다. `audience`는 `CLIENT_ID_METADATA_RESOURCES`의 값입니다. 이 값들을 바꾸면 다음에 문서를 새로 받을 때 고칩니다.

Hydra 클라이언트의 `metadata.new_domain`에는 [최근 등록된 도메인](#최근-등록된-도메인)을 물은 결과(`yes`, `no`, 묻지 않았거나 묻지 못했으면 `unknown`)가 있습니다.

`owner`가 다른 클라이언트는 고치거나 지우지 않습니다. 기능을 켜기 전에 `https://`로 시작하는 id로 직접 등록한 클라이언트가 있으면 그 `client_id`의 인가 요청은 400으로 응답합니다.

Hydra 클라이언트의 `redirect_uris`와 `post_logout_redirect_uris`는 문서에 적은 글자 그대로입니다. 문서에 포트 없는 `localhost` 주소가 있으면 `redirect_uris`에 [`127.0.0.1` 주소](#localhost-주소의-등록)를 더합니다.

Hydra 클라이언트의 `metadata.document_last_success_at`은 auth가 유효한 문서를 마지막으로 읽은 시각입니다. UTC로 기록합니다.

문서의 내용이 같아도 새로 읽으면 시각을 바꿉니다. 기억한 문서를 다시 쓰거나 문서를 받지 못하면 시각을 바꾸지 않습니다.

### localhost 주소의 등록

Hydra는 IP 주소로 적은 루프백 주소만 포트를 가리지 않고 받습니다. auth는 문서에 포트 없이 적은 `localhost` 주소마다 경로가 같은 `127.0.0.1` 주소를 Hydra 클라이언트에 함께 등록합니다. 문서에 그 주소가 이미 있으면 더하지 않습니다.

| 문서의 `redirect_uris` | Hydra 클라이언트의 `redirect_uris` |
| --- | --- |
| `http://localhost/callback` | `http://localhost/callback`, `http://127.0.0.1/callback` |
| `http://localhost:3118/callback` | `http://localhost:3118/callback` |

이 클라이언트의 인가 요청은 경로가 같은 `127.0.0.1` 주소로 보내도 받습니다.

auth는 포트를 붙인 `localhost` 주소의 인가 요청과 토큰 요청을 Hydra에 `127.0.0.1` 주소로 넘기고, 인가 응답을 클라이언트가 보낸 `localhost` 주소로 되돌립니다.

Hydra로 넘기는 인가 요청에는 `loopback_redirect_host=localhost`를 더합니다. Hydra의 로그인 요청과 인가 요청의 `request_url`에는 `127.0.0.1` 주소와 이 매개변수가 있습니다. 클라이언트는 이 매개변수를 보내지 않습니다.

`loopback_redirect_host`가 있는 인가 요청은 `redirect_uri`를 `localhost` 주소로 되돌렸을 때 문서가 받는 주소여야 합니다. 그렇지 않으면 400으로 응답합니다.

### ChatGPT 앱별 클라이언트의 등록

ChatGPT는 앱마다 `https://chatgpt.com/oauth/<앱>/client.json` 문서를 공개합니다. 이 문서의 `token_endpoint_auth_method`는 `private_key_jwt`이지만, 이 클라이언트의 토큰 요청에는 `client_assertion`이 없습니다.

auth는 이 문서의 `token_endpoint_auth_methods_supported`에 `none`이 있으면 Hydra 클라이언트를 `none`으로 등록합니다. 이 클라이언트는 토큰 요청에서 클라이언트를 인증하지 않습니다. 인가 코드는 PKCE 값과 함께, 갱신은 리프레시 토큰만으로 받습니다. `client_assertion`을 담은 토큰 요청은 `invalid_client`로 거절됩니다.

`none`이 없으면 [문서에서 정한 방식](#클라이언트가-준비할-문서)으로 등록합니다. ChatGPT 자체의 문서(`https://chatgpt.com/oauth/client.json`)도 같습니다.

## 문서를 다시 받는 시점

받은 문서는 응답의 `Cache-Control` `max-age` 동안 다시 씁니다.

`max-age`가 없거나 아래 [값](#값)의 최소 시간보다 짧으면 최소 시간 동안 다시 씁니다. `no-store`, `no-cache`가 있어도 같습니다.

`max-age`가 아래 값의 최대 시간보다 길어도 최대 시간이 지나면 다시 받습니다.

받지 못했거나 받지 않는 문서는 기억하지 않습니다. 다음 인가 요청에서 다시 받습니다.

다시 쓰는 시간이 지나면 인가 요청과 토큰 요청에서 문서를 다시 받습니다. 리프레시 토큰만 쓰는 클라이언트도 바뀐 `jwks_uri`와 서명 알고리즘이 반영됩니다.

같은 `jwks_uri`에서 키만 바꾸는 데는 문서를 고칠 필요가 없습니다([키를 기억하는 시간](#키를-기억하는-시간)).

## 문서를 확인하지 못하는 클라이언트

토큰 요청에서 문서를 확인하지 못해도 정한 기간까지는 마지막으로 확인한 값으로 토큰 요청을 계속 처리합니다. 기간은 유효한 문서를 마지막으로 읽은 시각(`metadata.document_last_success_at`)부터 셉니다.

| 실패 | 토큰 요청을 계속 처리하는 기간 |
| --- | --- |
| 일시적인 실패. 연결 실패, 시간 초과, 408, 429, 5xx 응답, [새로 받는 문서 수의 상한](#새로-받는-문서-수의-상한) | `CLIENT_ID_METADATA_MAX_STALE_AGE`(기본값 `168h`) |
| 그 밖의 실패. 404 같은 나머지 상태, 받지 않는 문서, Hydra가 등록하지 않는 값 | `CLIENT_ID_METADATA_FAILURE_GRACE`(기본값 `24h`) |
| 문서의 `client_id`가 문서 주소와 다름 | 없음 |

두 값은 0보다 긴 기간이어야 합니다. `CLIENT_ID_METADATA_MAX_STALE_AGE`가 `CLIENT_ID_METADATA_FAILURE_GRACE`보다 짧으면 시작하지 않습니다.

기간이 지난 뒤 처음 확인한 실패에도 이 기준을 적용합니다. 마지막으로 읽은 지 이틀이 지난 문서가 404로 답하면 그 요청에서 바로 끝납니다.

기간이 끝나면 auth는 Hydra 클라이언트를 지웁니다. 그 클라이언트의 리프레시 토큰과 인가 코드도 함께 지워집니다. 인가 요청에서 확인했을 때도 같습니다.

이미 발급한 액세스 토큰은 만료될 때까지 서명 검증을 통과합니다([유효 시간](clients.md#유효-시간)).

문서를 다시 확인할 수 있게 되면 새 인가 요청부터 로그인할 수 있습니다. 지워진 리프레시 토큰은 문서가 돌아와도 쓸 수 없습니다.

`document_last_success_at`이 없는 클라이언트는 문서를 처음 확인하지 못한 시각을 적고 그때부터 셉니다. `client_id`가 다른 문서를 받으면 이 클라이언트도 바로 지웁니다.

문서를 확인하지 못한 뒤 1분 동안은 토큰 요청에서 문서를 다시 받지 않습니다. 그사이에도 기간이 지나면 끝납니다.

policy 서비스를 여러 개 실행하면 다른 서비스가 지운 클라이언트의 인가 요청은 받은 문서를 다시 쓰는 시간이 지날 때까지 실패할 수 있습니다.

### 거절한 토큰 요청

auth가 Hydra로 넘기지 않은 토큰 요청에는 다음과 같이 응답합니다. 두 응답 모두 `Cache-Control: no-store`와 `Pragma: no-cache`가 있습니다.

| 상태 | 본문 | 경우 |
| --- | --- | --- |
| 400 | `{"error":"invalid_client"}` | 기간이 끝나 클라이언트를 지웠을 때 |
| 503 | `{"error":"temporarily_unavailable"}` | 클라이언트를 확인하거나 문서를 읽은 시각을 기록하거나 클라이언트를 지우는 데 필요한 Hydra 관리 API 요청이 실패했을 때. `Retry-After: 60`이 있습니다 |

클라이언트를 지운 뒤의 토큰 요청에는 Hydra가 401 `invalid_client`로 응답합니다.

Hydra 클라이언트를 지우지 못하면 `owner`와 문서를 읽은 시각을 다시 확인합니다. 다른 policy 서비스가 문서를 새로 읽었으면 삭제 표시를 남기지 않습니다.

등록이 그대로이면 `metadata.document_revocation_pending`에 `true`를 적고 다음 요청에서 다시 지웁니다. 삭제 표시가 있으면 문서가 돌아와도 이전 리프레시 토큰은 갱신되지 않습니다.

거절한 까닭은 policy 서비스 로그의 `Hydra로 넘기지 않은 토큰 요청` 줄에, 계속 처리한 요청의 실패는 `토큰 요청에서 문서로 맞추지 못한 클라이언트` 줄에 남습니다.

## 새로 받는 문서 수의 상한

1분 동안 새로 받는 문서의 수에는 상한이 둘 있습니다. 모든 클라이언트를 합친 상한과 등록 가능 도메인마다의 상한입니다. 값은 아래 [값](#값)에 있습니다.

등록 가능 도메인은 [Public Suffix List](https://publicsuffix.org/)의 공개 접미사에 라벨 하나를 더한 이름입니다. `a.example.com`과 `b.example.com`은 같은 `example.com`으로 셉니다.

등록 가능 도메인의 상한에 닿은 요청은 모든 클라이언트를 합친 수에 세지 않습니다.

`co.uk`처럼 호스트가 공개 접미사 자체인 `client_id`는 문서를 받지 않고 400으로 응답합니다.

기억한 문서를 다시 쓰는 요청은 세지 않습니다.

문서를 바꾸면 기억한 문서가 만료된 뒤의 인가 요청부터 바뀐 문서를 씁니다. 바뀐 문서가 유효하면 이미 발급한 토큰과 리프레시 토큰은 그대로입니다.

## 쓰지 않는 클라이언트 정리

auth가 Hydra에 만든 클라이언트를 지우는 것은 인가 요청이나 토큰 요청에서 문서를 확인할 수 없을 때뿐입니다([문서를 확인하지 못하는 클라이언트](#문서를-확인하지-못하는-클라이언트)). 더 이상 요청하지 않는 클라이언트는 남습니다.

만든 클라이언트는 Hydra 관리 API의 `GET /admin/clients?owner=client-id-metadata-document`로 찾습니다.

지우는 명령은 [클라이언트 등록](../integrate/registration.md)의 `hydra` 셸 함수로 실행합니다.

```bash
hydra delete client -e http://127.0.0.1:4445 "https://app.example.com/oauth/client.json"
```

지운 클라이언트는 그 `client_id`의 다음 인가 요청에서 문서를 다시 받을 때 새로 만들어집니다.

## 값

{% include-markdown "../_generated/client-id-metadata.md" %}
