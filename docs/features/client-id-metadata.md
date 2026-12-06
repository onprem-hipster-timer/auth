# URL client_id

`client_id`가 `https://` 주소인 클라이언트는 Hydra에 미리 등록하지 않고 로그인할 수 있습니다. auth는 그 주소에서 클라이언트 정보 문서(Client ID Metadata Document, [draft-ietf-oauth-client-id-metadata-document](https://datatracker.ietf.org/doc/draft-ietf-oauth-client-id-metadata-document/))를 받아 확인합니다.

이 기능은 기본으로 꺼져 있습니다. 끄면 `https://`로 시작하는 `client_id`도 다른 `client_id`처럼 Hydra에 등록한 클라이언트만 받습니다.

## 켜는 방법

`.env`에 `CLIENT_ID_METADATA_ENABLED=true`를 넣고 배포 디렉터리에서 `docker compose up -d`를 다시 실행합니다. [2단계 인증](second-factor.md)(`SECOND_FACTOR_ENABLED=true`)도 켜야 하며, 켜지 않으면 policy 서비스와 `config`가 실행되지 않습니다. Kubernetes에서는 같은 값을 `auth-env` Secret에 넣고 Pod를 다시 만듭니다.

켜면 Envoy가 토큰 요청(`/oauth2/token`)도 policy 서비스를 거쳐 Hydra로 전달합니다.

문서는 언제나 `smokescreen` 컨테이너(HTTP CONNECT 프록시)를 거쳐 받습니다. 프록시 주소는 `CLIENT_ID_METADATA_PROXY`로 바꿉니다.

켜면 discovery 문서(`/.well-known/openid-configuration`, `/.well-known/oauth-authorization-server`)의 `client_id_metadata_document_supported`가 `true`입니다.

켜면 discovery 문서의 `scopes_supported`에 읽기 scope와 쓰기 scope가 더해집니다([요청할 수 있는 scope](#요청할-수-있는-scope)).

## 문서 주소의 이름 풀이

문서 주소의 호스트 이름은 기본으로 policy 서비스가 실행되는 환경의 이름 풀이로 풉니다.

`.env`(Kubernetes에서는 `auth-env` Secret)의 `CLIENT_ID_METADATA_RESOLVER`에 DNS over HTTPS([RFC 8484](https://www.rfc-editor.org/rfc/rfc8484)) 주소를 넣으면 문서 주소의 호스트 이름을 그 주소에만 묻습니다. 시스템의 이름 풀이와 `/etc/hosts`는 쓰지 않습니다.

```
CLIENT_ID_METADATA_RESOLVER=https://dns.quad9.net/dns-query
```

이 값을 넣으면 그 resolver가 사용할 수 있는 주소로 답하지 않은 이름의 문서는 받지 않습니다. 이름을 걸러 내는 resolver를 지정하면 그 resolver가 막은 이름의 `client_id`는 확인하지 못한 인가 요청이 됩니다.

resolver가 `0.0.0.0`이나 `::`로 답한 이름은 400으로 응답합니다. 이름이 없다는 답(NXDOMAIN)이나 주소가 없는 답, resolver의 오류 응답과 시간 초과는 503으로 응답합니다.

resolver 주소의 호스트 이름은 시스템의 이름 풀이로 풉니다. resolver에는 Smokescreen을 거치지 않고 바로 연결하므로, 내부 네트워크의 resolver도 지정할 수 있습니다.

값은 사용자 정보와 프래그먼트가 없는 `https://` 주소여야 합니다. 다른 값이면 policy 서비스와 `config`가 실행되지 않습니다.

이름을 걸러 내는 DNS over HTTPS resolver의 예는 Quad9(`https://dns.quad9.net/dns-query`), DNS4EU의 Protective Resolution(`https://protective.joindns4.eu/dns-query`), Control D의 Malware 필터(`https://freedns.controld.com/p1`)입니다. 걸러 내는 기준은 각 서비스의 문서에 있습니다.

## 클라이언트가 준비할 문서

클라이언트는 `client_id` 주소에서 `application/json`으로 다음 문서를 응답합니다.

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

문서 주소의 호스트는 100자까지, 라벨(점으로 나눈 부분)은 다섯 개까지입니다. 넘는 `client_id`는 문서를 받지 않고 400으로 응답합니다.

클라이언트는 비밀 값 없이 PKCE로 토큰을 받는 공개 클라이언트입니다. `client_secret`이 있거나 비밀 값을 쓰는 인증 방식만 적은 문서는 받지 않습니다.

`redirect_uris`에는 `https` 주소와 루프백 `http` 주소(`127.0.0.1`, `[::1]`, `localhost`)를 적을 수 있습니다.

문서의 크기와 받는 시간의 상한은 아래 [값](#값)에 있습니다.

## 인가 요청

인가 요청과 토큰 요청은 [클라이언트와 토큰](clients.md#인가-요청과-토큰-요청)과 같습니다. `client_id`에 문서 주소를 넣고, `redirect_uri`는 하나만 보냅니다.

`redirect_uri`는 문서의 `redirect_uris` 중 하나와 글자 그대로 같아야 합니다.

루프백 `http` 주소는 포트만 달라도 받습니다. 호스트는 문서에 적은 표기(`127.0.0.1`, `[::1]`, `localhost`)와 같아야 합니다.

인가 응답은 클라이언트가 보낸 `redirect_uri`의 표기 그대로 돌아옵니다. 토큰 요청에도 같은 `redirect_uri`를 보냅니다.

루프백 `redirect_uri`를 `localhost`나 `[::1]`로 적은 인가 요청은 `response_mode`를 `query`나 `fragment`로만 보낼 수 있습니다.

인가 요청은 쿼리 문자열로만 보냅니다. 문서 주소를 `client_id`로 담은 POST 인가 요청은 받지 않습니다.

`request`나 `request_uri` 매개변수가 있는 인가 요청은 받지 않습니다. 매개변수는 모두 쿼리 문자열에 직접 담습니다.

`login_verifier`, `consent_verifier`는 Hydra가 로그인과 인가 뒤에 붙이는 값입니다. 빈 값이나 공백뿐인 값, 두 번 이상 담은 값이 있는 인가 요청은 받지 않습니다.

auth는 Hydra로 넘기는 인가 요청의 `prompt`에 `login`을 더합니다([OpenID Connect Core 1.0 3.1.2.1](https://openid.net/specs/openid-connect-core-1_0.html#AuthRequest)). 브라우저에 이전 로그인이 남아 있어도 Hydra는 로그인을 건너뛰지 않고 로그인 화면으로 보냅니다.

`prompt`에 `none`을 담은 인가 요청은 로그인 화면 없이 `redirect_uri`로 `error=login_required`를 받습니다.

요청 제한을 켜 두었으면(`RATE_LIMIT_ENABLED`) Envoy가 인가 엔드포인트(`/oauth2/auth`)의 요청을 클라이언트 주소마다 셉니다. 허용 횟수는 [요청 제한](rate-limits.md)의 클라이언트 IP 제한과 같고, Kratos로 가는 요청과 함께 셉니다.

로그인 한 번에 인가 엔드포인트 요청은 세 번입니다. 처음 요청, 로그인 뒤 요청, 인가 화면 뒤 요청을 모두 셉니다.

## 요청할 수 있는 scope

URL `client_id` 클라이언트가 요청할 수 있는 scope는 셋입니다.

| scope | 이름 | 주는 조건 |
| --- | --- | --- |
| 읽기 | `CLIENT_ID_METADATA_READ_SCOPE`(기본값 `mcp:read`) | 사용자가 인가 화면에서 허용하면 줍니다 |
| 쓰기 | `CLIENT_ID_METADATA_WRITE_SCOPE`(기본값 `mcp:write`) | 사용자가 인가 화면에서 쓰기를 켜고 허용했을 때만 줍니다 |
| 리프레시 토큰 | `offline_access` | 사용자가 허용하면 줍니다 |

준 scope만 액세스 토큰의 `scp`에 들어갑니다. 액세스 토큰에는 계정의 이메일 주소와 이름이 들어가지 않습니다([토큰 클레임](clients.md#토큰-클레임)). 리프레시 토큰으로 갱신한 액세스 토큰의 `scp`도 처음과 같습니다.

리프레시 토큰은 `offline_access`를 요청한 인가에만 발급됩니다.

이 밖의 scope(`openid`, `offline` 포함)를 요청하면 Hydra가 `redirect_uri`로 `error=invalid_scope`를 보냅니다.

쓰기를 켜지 않고 허용한 클라이언트가 쓰기 scope를 받으려면 쓰기 scope를 담아 인가 요청을 다시 보냅니다. 사용자는 인가 화면에서 다시 결정합니다.

discovery 문서의 `scopes_supported`에는 Hydra가 언제나 넣는 `offline_access`, `offline`, `openid` 뒤에 읽기 scope와 쓰기 scope가 있습니다.

## resource

URL `client_id` 클라이언트의 인가 요청에는 토큰을 쓸 리소스 서버를 `resource` 매개변수([RFC 8707](https://www.rfc-editor.org/rfc/rfc8707))로 하나 이상 담습니다.

이 클라이언트가 지정할 수 있는 값은 `.env`(Kubernetes에서는 `auth-env` Secret)의 `CLIENT_ID_METADATA_RESOURCES`에 쉼표로 구분해 적습니다.

```
CLIENT_ID_METADATA_RESOURCES=https://mcp.example.com/mcp
```

값은 리소스 서버가 보호된 리소스 메타데이터([RFC 9728](https://www.rfc-editor.org/rfc/rfc9728))의 `resource`로 공개하는 값과 글자 하나까지 같아야 합니다. 대소문자나 끝의 `/`가 다르면 다른 값입니다.

| 인가 요청 | 결과 |
| --- | --- |
| 목록에 있는 `resource`만 지정 | 지정한 값이 액세스 토큰의 `aud`가 됩니다. 리프레시 토큰으로 갱신한 액세스 토큰의 `aud`도 같습니다 |
| `resource` 없음 | 인가 화면 없이 `redirect_uri`로 `error=invalid_target`을 보냅니다 |
| 목록에 없는 `resource`가 하나라도 있음 | 인가 화면 없이 `redirect_uri`로 `error=invalid_target`을 보냅니다 |

`CLIENT_ID_METADATA_RESOURCES`를 비워 두면 URL `client_id` 클라이언트의 인가 요청은 모두 `invalid_target`으로 거부됩니다.

값은 프래그먼트가 없는 `https://` 절대 주소여야 합니다. 다른 값이면 policy 서비스와 `config`가 실행되지 않습니다.

## 인가 화면

URL `client_id` 클라이언트의 인가는 사용자가 10분 안에 2단계 인증을 마친 세션에서만 수락됩니다. 아니면 인가 화면 없이 `access_denied`로 거부됩니다([2단계 인증](second-factor.md#url-client_id-클라이언트의-인가)).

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

묻는 이름은 문서를 받을 때 주소를 얻은 호스트 이름 그대로입니다. `client_id`가 `https://app.example.com/...`이면 `app.example.com`을 묻고, `example.com`에 주소가 없어도 안내하지 않습니다.

이 resolver에 묻지 못하면(시간 초과, 오류 응답) 안내 없이 인가 화면을 보입니다. 이 확인은 인가 요청을 막지 않습니다.

결과는 기억한 문서를 다시 쓰는 동안 그대로 씁니다. 묻는 수는 [새로 받는 문서 수의 상한](#새로-받는-문서-수의-상한)에 세지 않습니다.

resolver 주소의 호스트 이름은 시스템의 이름 풀이로 풀고, 요청은 Smokescreen을 거치지 않습니다. 값은 `CLIENT_ID_METADATA_RESOLVER`와 같이 사용자 정보와 프래그먼트가 없는 `https://` 주소여야 합니다.

### 승인 철회

사용자는 연결된 앱 화면에서 이 클라이언트의 승인을 보고 철회할 수 있습니다([승인한 클라이언트](consent.md#승인한-클라이언트)). 철회하면 이 클라이언트가 받은 리프레시 토큰은 더 이상 갱신되지 않습니다.

## 확인하지 못한 인가 요청

문서를 받지 못했거나, 받지 않는 문서이거나, `redirect_uri`가 문서에 없으면 auth가 클라이언트의 `redirect_uri`로 보내지 않고 바로 응답합니다. 본문은 까닭과 상관없이 같습니다.

| 상태 | 본문 | 경우 |
| --- | --- | --- |
| 503 | `{"error":{"id":"invalid_client","code":503,"status":"Service Unavailable","reason":"클라이언트를 확인할 수 없습니다."}}` | 문서 주소나 Hydra에 연결하지 못했거나 시간 안에 응답이 없을 때, 5xx 응답, 1분 동안 새로 받은 문서 수가 아래 [값](#값)의 상한(모든 클라이언트 합계 또는 등록 가능 도메인마다)에 닿았을 때 |
| 400 | `{"error":{"id":"invalid_client","code":400,"status":"Bad Request","reason":"클라이언트를 확인할 수 없습니다."}}` | 그 밖의 경우 |

까닭은 policy 서비스 로그의 `client_id 문서로 확인하지 못한 인가 요청` 줄에 남습니다.

## Hydra의 클라이언트

auth는 확인한 문서와 같은 공개 클라이언트를 Hydra에 만들고, 문서가 바뀌면 고칩니다. Hydra 클라이언트의 `owner`는 `client-id-metadata-document`입니다.

Hydra 클라이언트의 `scope`는 읽기 scope, 쓰기 scope, `offline_access`입니다. `audience`는 `CLIENT_ID_METADATA_RESOURCES`의 값입니다. 이 값들을 바꾸면 다음에 문서를 새로 받을 때 고칩니다.

Hydra 클라이언트의 `metadata.new_domain`에는 [최근 등록된 도메인](#최근-등록된-도메인)을 물은 결과(`yes`, `no`, 묻지 않았거나 묻지 못했으면 `unknown`)가 있습니다.

`owner`가 다른 클라이언트는 고치지 않습니다. 기능을 켜기 전에 `https://`로 시작하는 id로 직접 등록한 클라이언트가 있으면 그 `client_id`의 인가 요청은 400으로 응답합니다.

루프백 redirect URI는 Hydra 클라이언트에 포트 없이 `127.0.0.1` 표기로 등록됩니다. auth는 `localhost`, `[::1]` 표기의 인가 요청과 토큰 요청을 Hydra에 `127.0.0.1` 표기로 넘기고, 인가 응답을 원래 표기로 되돌립니다.

이 표기를 기억하려고 auth는 Hydra로 넘기는 인가 요청에 `loopback_redirect_host` 매개변수를 더합니다. Hydra 로그인 요청의 `request_url`에도 이 매개변수가 있습니다.

auth는 문서를 받은 뒤 마지막으로 맞춘 값과 같으면 Hydra를 부르지 않습니다.

## 문서를 다시 받는 시점

받은 문서는 응답의 `Cache-Control` `max-age` 동안 다시 씁니다.

`max-age`가 없거나 아래 [값](#값)의 최소 시간보다 짧으면 최소 시간 동안 다시 씁니다. `no-store`, `no-cache`가 있어도 같습니다.

`max-age`가 아래 값의 최대 시간보다 길어도 최대 시간이 지나면 다시 받습니다.

받지 못했거나 받지 않는 문서는 기억하지 않습니다. 다음 인가 요청에서 다시 받습니다.

## 새로 받는 문서 수의 상한

1분 동안 새로 받는 문서의 수에는 상한이 둘 있습니다. 모든 클라이언트를 합친 상한과 등록 가능 도메인마다의 상한입니다. 값은 아래 [값](#값)에 있습니다.

등록 가능 도메인은 [Public Suffix List](https://publicsuffix.org/)의 공개 접미사에 라벨 하나를 더한 이름입니다. `a.example.com`과 `b.example.com`은 같은 `example.com`으로 셉니다.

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
