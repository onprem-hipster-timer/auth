# URL client_id

`client_id`가 `https://` 주소인 클라이언트는 Hydra에 미리 등록하지 않고 로그인할 수 있습니다. auth는 그 주소에서 클라이언트 정보 문서(Client ID Metadata Document, [draft-ietf-oauth-client-id-metadata-document](https://datatracker.ietf.org/doc/draft-ietf-oauth-client-id-metadata-document/))를 받아 확인합니다.

이 기능은 기본으로 꺼져 있습니다. 끄면 `https://`로 시작하는 `client_id`도 다른 `client_id`처럼 Hydra에 등록한 클라이언트만 받습니다.

## 켜는 방법

`.env`에 `CLIENT_ID_METADATA_ENABLED=true`를 넣고 배포 디렉터리에서 `docker compose up -d`를 다시 실행합니다. Kubernetes에서는 같은 값을 `auth-env` Secret에 넣고 Pod를 다시 만듭니다.

켜면 Envoy가 토큰 요청(`/oauth2/token`)도 policy 서비스를 거쳐 Hydra로 전달합니다.

문서는 언제나 `smokescreen` 컨테이너(HTTP CONNECT 프록시)를 거쳐 받습니다. 프록시 주소는 `CLIENT_ID_METADATA_PROXY`로 바꿉니다.

켜면 discovery 문서(`/.well-known/openid-configuration`, `/.well-known/oauth-authorization-server`)의 `client_id_metadata_document_supported`가 `true`입니다.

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

클라이언트는 비밀 값 없이 PKCE로 토큰을 받는 공개 클라이언트입니다. `client_secret`이 있거나 비밀 값을 쓰는 인증 방식만 적은 문서는 받지 않습니다.

`redirect_uris`에는 `https` 주소와 루프백 `http` 주소(`127.0.0.1`, `[::1]`, `localhost`)를 적을 수 있습니다.

문서의 크기와 받는 시간의 상한은 아래 [값](#값)에 있습니다.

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

## 연결하지 않는 주소

auth는 문서 주소의 호스트 이름을 풀고, 받은 IP 주소를 하나씩 확인합니다. 이름을 푸는 곳은 [문서 주소의 이름 풀이](#문서-주소의-이름-풀이)에 있습니다.

아래 표의 대역에 드는 주소에는 연결하지 않습니다. IANA의 [IPv4](https://www.iana.org/assignments/iana-ipv4-special-registry/), [IPv6](https://www.iana.org/assignments/iana-ipv6-special-registry/) Special-Purpose Address Registry에 있는 모든 대역과 멀티캐스트, 예약 대역입니다. Registry에서 전역으로 도달할 수 있다고 표시한 대역도 포함합니다.

{% include-markdown "../_generated/client-id-refused-ranges.md" %}

IPv6는 `2000::/3` 안의 주소에만 연결합니다.

IPv4를 담은 IPv6 주소(`::ffff:0:0/96`)는 그 IPv4 주소로 확인하고, 그 IPv4 주소로 연결합니다.

영역(zone)이 붙은 IPv6 주소에는 연결하지 않습니다.

연결하는 포트는 아래 [값](#값)의 포트 하나뿐입니다.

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

## 인가 요청

인가 요청과 토큰 요청은 [클라이언트와 토큰](clients.md#인가-요청과-토큰-요청)과 같습니다. `client_id`에 문서 주소를 넣고, `redirect_uri`는 하나만 보냅니다.

`redirect_uri`는 문서의 `redirect_uris` 중 하나와 글자 그대로 같아야 합니다.

루프백 `http` 주소는 포트만 달라도 받습니다. 호스트는 문서에 적은 표기(`127.0.0.1`, `[::1]`, `localhost`)와 같아야 합니다.

인가 응답은 클라이언트가 보낸 `redirect_uri`의 표기 그대로 돌아옵니다. 토큰 요청에도 같은 `redirect_uri`를 보냅니다.

루프백 `redirect_uri`를 `localhost`나 `[::1]`로 적은 인가 요청은 `response_mode`를 `query`나 `fragment`로만 보낼 수 있습니다.

인가 요청은 쿼리 문자열로만 보냅니다. 문서 주소를 `client_id`로 담은 POST 인가 요청은 받지 않습니다.

`request`나 `request_uri` 매개변수가 있는 인가 요청은 받지 않습니다. 매개변수는 모두 쿼리 문자열에 직접 담습니다.

요청 제한을 켜 두었으면(`RATE_LIMIT_ENABLED`) Envoy가 인가 엔드포인트(`/oauth2/auth`)의 요청을 클라이언트 주소마다 셉니다. 허용 횟수는 [요청 제한](rate-limits.md)의 클라이언트 IP 제한과 같고, Kratos로 가는 요청과 함께 셉니다.

로그인 한 번에 인가 엔드포인트 요청은 세 번입니다. 처음 요청, 로그인 뒤 요청, 인가 화면 뒤 요청을 모두 셉니다.

## 확인하지 못한 인가 요청

문서를 받지 못했거나, 받지 않는 문서이거나, `redirect_uri`가 문서에 없으면 auth가 클라이언트의 `redirect_uri`로 보내지 않고 바로 응답합니다. 본문은 까닭과 상관없이 같습니다.

| 상태 | 본문 | 경우 |
| --- | --- | --- |
| 503 | `{"error":{"id":"invalid_client","code":503,"status":"Service Unavailable","reason":"클라이언트를 확인할 수 없습니다."}}` | 문서 주소나 Hydra에 연결하지 못했거나 시간 안에 응답이 없을 때, 5xx 응답, 1분 동안 새로 받은 문서 수가 아래 [값](#값)의 상한(모든 클라이언트 합계 또는 등록 가능 도메인마다)에 닿았을 때 |
| 400 | `{"error":{"id":"invalid_client","code":400,"status":"Bad Request","reason":"클라이언트를 확인할 수 없습니다."}}` | 그 밖의 경우 |

까닭은 policy 서비스 로그의 `client_id 문서로 확인하지 못한 인가 요청` 줄에 남습니다.

## Hydra의 클라이언트

auth는 확인한 문서와 같은 공개 클라이언트를 Hydra에 만들고, 문서가 바뀌면 고칩니다. Hydra 클라이언트의 `owner`는 `client-id-metadata-document`입니다.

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
