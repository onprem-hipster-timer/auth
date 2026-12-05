<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 이름 | 읽는 곳 | 기본값 | 설명 |
| --- | --- | --- | --- |
| `MAIL_SUBMIT_HOOK_URL` | policy 서비스 | 없음 | 메일 발송이 필요한 요청이 성공했을 때 POST 요청(본문 `{}`)을 보낼 URL. 설정하지 않으면 호출하지 않는다. 시작 시 검증하지 않는다. 연결할 수 없거나 2xx 이외의 응답이 오면 `메일 제출 훅 요청 실패` 로그를 남기며 클라이언트 응답에는 영향이 없다 |
| `MAIL_SUBMIT_HOOK_HEADER` | policy 서비스 | 없음 | 메일 제출 훅 요청에 추가할 헤더(`이름: 값` 형식). 설정하지 않으면 추가하지 않는다. 형식이 잘못되면 실행되지 않는다 |
| `RATE_LIMIT_ENABLED` | policy 서비스 | `true` | 요청 제한 사용 여부. `true`, `false`, `1`, `0` 등을 지정한다. 해석할 수 없는 값이면 실행되지 않는다 |
| `GUEST_ENABLED` | policy 서비스 | `false` | 게스트 기능 사용 여부. `true`, `false`, `1`, `0` 등을 지정한다. 해석할 수 없는 값이면 실행되지 않는다 |
| `KRATOS_GUEST_SCHEMA_ID` | policy 서비스 | `guest` | 게스트 계정의 Kratos identity schema id |
| `TURNSTILE_SECRET_KEY` | policy 서비스 | 없음 | Turnstile siteverify에 전송하는 비밀 키. 게스트 기능을 활성화한 상태에서 설정하지 않으면 실행되지 않는다 |
| `TURNSTILE_VERIFY_URL` | policy 서비스 | `https://challenges.cloudflare.com/turnstile/v0/siteverify` | Turnstile 토큰을 검증하는 siteverify 주소. 게스트 기능을 활성화했을 때만 사용한다. 시작 시 검증하지 않는다. 연결할 수 없는 주소이면 게스트 요청마다 `guest_verification_unavailable`로 응답하고 `Turnstile 확인 실패` 로그를 남긴다 |
| `AUTH_PUBLIC_URL` | policy 서비스 | 없음 | 클라이언트가 접속하는 외부 주소. Hydra의 issuer는 이 값 뒤에 `/`를 붙인 값이다. policy 서비스는 Hydra가 클라이언트에 보내는 인가 응답에 이 issuer를 `iss`로 추가한다. 설정하지 않으면 실행되지 않는다 |
| `CLIENT_ID_METADATA_ENABLED` | policy 서비스 | `false` | client_id가 `https://`로 시작하는 OAuth 2.0 클라이언트를 그 주소의 Client ID Metadata Document로 받을지 여부. `true`, `false`, `1`, `0` 등을 지정한다. 켜면 policy 서비스가 인가 요청마다 문서를 확인하고 Hydra에 같은 공개 클라이언트를 만들거나 바꾸며, Envoy가 토큰 요청도 policy 서비스를 거쳐 Hydra로 전달한다. 해석할 수 없는 값이면 실행되지 않는다 |
| `CLIENT_ID_METADATA_PROXY` | policy 서비스 | `127.0.0.1:4750` | Client ID Metadata Document를 가져올 때 거치는 HTTP CONNECT 프록시의 `호스트:포트`. 기본값은 배포 구성의 Smokescreen이 받는 주소다. 문서는 언제나 이 프록시를 거쳐 가져온다. 시작 시 검증하지 않으며, 연결할 수 없는 주소이면 문서를 가져오지 못한다 |
| `CLIENT_ID_METADATA_RESOLVER` | policy 서비스 | 없음 | Client ID Metadata Document 주소의 호스트 이름을 푸는 DNS over HTTPS(RFC 8484) 주소(예: `https://dns.example.net/dns-query`). 설정하면 문서 주소의 호스트 이름을 이 주소에만 A, AAAA로 묻고, 사용할 수 있는 주소로 답하지 않은 이름의 문서는 가져오지 않는다. 이 주소의 호스트 이름은 시스템의 이름 풀이로 풀고, 요청은 Smokescreen을 거치지 않는다. 설정하지 않으면 시스템의 이름 풀이를 쓴다. 사용자 정보, 프래그먼트가 없는 https 주소가 아니면 실행되지 않는다 |
| `CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER` | policy 서비스 | 없음 | 최근 등록한 도메인에는 주소로 답하지 않는 DNS over HTTPS(RFC 8484) resolver의 주소. 설정하면 Client ID Metadata Document를 새로 받을 때마다 `client_id` 주소의 등록 가능 도메인을 이 주소에 A, AAAA로 묻고, 사용할 수 있는 주소로 답하지 않으면 인가 화면에 최근 등록한 도메인이라고 알린다. 묻지 못하면 확인하지 못한 것으로 두며 인가를 막지 않는다. 이 주소의 호스트 이름은 시스템의 이름 풀이로 풀고, 요청은 Smokescreen을 거치지 않는다. 사용자 정보, 프래그먼트가 없는 https 주소가 아니면 실행되지 않는다 |
| `CLIENT_ID_METADATA_TRUSTED_CLIENTS` | policy 서비스 | 없음 | 인가 화면이 문서의 `client_name`을 클라이언트 이름으로 보여 주는 `client_id` 주소(쉼표로 구분). 글자 그대로 같은 `client_id`만 맞는다. 이 클라이언트의 문서는 모든 클라이언트를 합친 1분 상한에 세지 않는다. 루프백 redirect URI로 온 인가 요청에는 이름을 보여 주지 않는다. `client_id`로 받지 않는 주소나 빈 항목이 있으면 실행되지 않는다 |
| `CLIENT_ID_METADATA_READ_SCOPE` | policy 서비스 | `mcp:read` | `client_id`가 https 주소인 클라이언트가 요청할 수 있는 읽기 scope. 요청하면 인가 화면에서 허용할 때 함께 준다. scope 이름으로 쓸 수 없는 값, `offline_access`, `offline`, `openid`, 쓰기 scope와 같은 값이면 실행되지 않는다 |
| `CLIENT_ID_METADATA_WRITE_SCOPE` | policy 서비스 | `mcp:write` | `client_id`가 https 주소인 클라이언트가 요청할 수 있는 쓰기 scope. 요청해도 사용자가 인가 화면에서 켰을 때만 준다. scope 이름으로 쓸 수 없는 값, `offline_access`, `offline`, `openid`, 읽기 scope와 같은 값이면 실행되지 않는다 |
| `TRUSTED_PROXY_HOPS` | config(Envoy 설정 생성) | `0` | Envoy 앞에서 `X-Forwarded-For`에 연결한 상대의 주소를 덧붙이는 프록시의 수. Envoy가 `X-Forwarded-For`를 오른쪽부터 세어 1이면 맨 오른쪽 항목, 2이면 그 왼쪽 항목을 클라이언트 주소로 사용한다(요청 제한, 접근 로그). 예: 1이면 `1.1.1.1, 203.0.113.7`에서 `203.0.113.7`. 항목이 이 수보다 적거나 그 항목이 IP 하나가 아니면 Envoy에 연결한 상대의 주소를 사용한다. 0이면 `X-Forwarded-For`를 읽지 않고 Envoy에 연결한 상대의 주소를 사용한다. Envoy에는 이 수만큼의 프록시를 거쳐서만 연결할 수 있어야 한다. 0부터 10까지의 정수가 아니면 실행되지 않는다 |
| `RATE_LIMIT_ENABLED` | config(Envoy 설정 생성) | `true` | 요청 제한 사용 여부. `true`, `false`, `1`, `0` 등을 지정한다. 해석할 수 없는 값이면 실행되지 않는다 |
| `RATE_LIMIT_PER_IP` | config(Envoy 설정 생성) | `60` | Envoy가 클라이언트 IP 단위로 세는 요청 제한의 허용 횟수. 메서드와 상관없이 IP마다 이 횟수까지 연달아 받고, 집계 기간마다 이 횟수만큼 고르게 다시 채운다. 1 이상의 정수를 지정한다. 해석할 수 없거나 1보다 작은 값이면 실행되지 않는다 |
| `RATE_LIMIT_PER_IDENTIFIER` | config(Envoy 설정 생성) | `5` | Envoy가 메서드, 제출 경로, 식별자 단위로 세는 요청 제한의 허용 횟수. 클라이언트 IP와 상관없이 같은 식별자를 함께 센다. 식별자마다 이 횟수까지 연달아 받고, 집계 기간마다 이 횟수만큼 고르게 다시 채운다. 1 이상의 정수를 지정한다. 해석할 수 없거나 1보다 작은 값이면 실행되지 않는다 |
| `RATE_LIMIT_WINDOW_SECONDS` | config(Envoy 설정 생성) | `60` | 요청 제한의 집계 기간(초). 두 요청 제한에 함께 적용한다. 1 이상의 정수를 지정한다. 해석할 수 없거나 1보다 작은 값이면 실행되지 않는다 |
| `ORIGIN_HEADER_NAME` | config(Envoy 설정 생성) | 없음 | Envoy가 모든 요청에 요구하는 헤더의 이름. 설정하면 이 헤더의 값이 `ORIGIN_HEADER_VALUE`와 정확히 같지 않은 요청에 policy 서비스를 호출하지 않고 403으로 응답하며(`/healthz` 제외), Kratos와 Hydra로 전달하기 전에 이 헤더를 제거한다. `ORIGIN_HEADER_VALUE`와 함께 설정해야 한다. 헤더 이름으로 사용할 수 없는 값이면 실행되지 않는다 |
| `ORIGIN_HEADER_VALUE` | config(Envoy 설정 생성) | 없음 | `ORIGIN_HEADER_NAME` 헤더에 요구하는 값. `ORIGIN_HEADER_NAME`과 함께 설정해야 한다. 헤더 값으로 사용할 수 없는 값이면 실행되지 않는다 |
| `CORS_ALLOWED_ORIGINS` | config(Envoy 설정 생성) | 없음 | 교차 출처 요청을 허용할 출처(쉼표로 구분, 예: `https://app.example.com`). 설정하면 Envoy가 허용한 출처의 사전 요청(preflight)에 직접 응답하고 Kratos, Hydra 경로의 모든 응답에 CORS 헤더를 추가한다. 설정하지 않으면 CORS 헤더를 추가하지 않는다. `스킴://호스트[:포트]` 형식이 아닌 항목이나 빈 항목이 있으면 실행되지 않는다 |
| `AUTH_ADMIN_LISTEN` | config(Envoy 설정 생성) | 없음 | 관리 리스너를 열 호스트 주소와 포트(예: 10.0.0.5:8081). 설정하면 Envoy가 관리 리스너(포트 8081)를 열고 deploy/compose.yaml이 그 포트를 이 주소에 연결한다. 관리 리스너는 관리 경로 표의 요청만 Kratos 관리 API로 전달한다. 설정하지 않으면 관리 리스너를 열지 않는다 |
| `ADMIN_JWT_ISSUER` | config(Envoy 설정 생성) | 없음 | 공개 리스너의 관리 경로가 요구하는 토큰의 iss. `ADMIN_JWT_ISSUER`, `ADMIN_JWT_JWKS_URI`, `ADMIN_JWT_AUDIENCE`, `ADMIN_JWT_SUBJECTS`를 모두 설정하면 공개 리스너가 관리 경로 표의 요청을 토큰 확인 후 Kratos 관리 API로 전달한다. 일부만 설정하면 실행되지 않는다 |
| `ADMIN_JWT_JWKS_URI` | config(Envoy 설정 생성) | 없음 | 관리 경로의 토큰 서명을 확인할 JWKS 주소(http 또는 https). Envoy가 시작할 때와 10분마다 받는다. https 주소의 인증서는 Envoy 이미지의 CA 인증서로 확인한다. 주소 형식이 아니면 실행되지 않는다 |
| `ADMIN_JWT_AUDIENCE` | config(Envoy 설정 생성) | 없음 | 관리 경로의 토큰 aud에 있어야 하는 값 |
| `ADMIN_JWT_SUBJECTS` | config(Envoy 설정 생성) | 없음 | 관리 경로를 호출할 수 있는 토큰의 sub(쉼표로 구분). 빈 항목이 있으면 실행되지 않는다 |
| `KRATOS_HOOK_URL` | config(Envoy 설정 생성) | 없음 | Kratos가 게스트 identity의 로그인 직후와 설정 변경 저장 전에 호출할 애플리케이션 훅 주소의 기준(예: `http://app:8000/internal/kratos/hooks`). 뒤에 `/login`, `/settings/profile`, `/settings/password`, `/settings/oidc`를 붙여 POST로 호출하며, 요청의 `Authorization` 헤더는 auth가 발급한 액세스 토큰(`Bearer`)이다. `KRATOS_HOOK_AUDIENCE`와 함께 설정해야 하며 설정하지 않으면 훅을 호출하지 않는다. 사용자 정보, 쿼리 문자열이 없는 http, https 주소가 아니면 실행되지 않는다 |
| `KRATOS_HOOK_AUDIENCE` | config(Envoy 설정 생성) | 없음 | 훅 요청 토큰의 aud. 애플리케이션 API가 검증하는 audience와 다른 값을 지정한다. `KRATOS_HOOK_URL`을 설정하고 이 값을 비워 두거나, 공백이 있는 값이면 실행되지 않는다 |
| `KRATOS_HOOK_CLIENT_ID` | config(Envoy 설정 생성) | `kratos-hook` | 훅 요청 토큰을 발급받는 Hydra OAuth 2.0 클라이언트의 id이자 토큰의 sub. 영문자, 숫자, `.`, `_`, `-`가 아닌 문자가 있으면 실행되지 않는다 |
| `KRATOS_GUEST_SCHEMA_ID` | config(Envoy 설정 생성) | `guest` | 게스트 계정의 Kratos identity schema id |
| `CLIENT_ID_METADATA_ENABLED` | config(Envoy 설정 생성) | `false` | client_id가 `https://`로 시작하는 OAuth 2.0 클라이언트를 그 주소의 Client ID Metadata Document로 받을지 여부. `true`, `false`, `1`, `0` 등을 지정한다. 켜면 policy 서비스가 인가 요청마다 문서를 확인하고 Hydra에 같은 공개 클라이언트를 만들거나 바꾸며, Envoy가 토큰 요청도 policy 서비스를 거쳐 Hydra로 전달한다. 해석할 수 없는 값이면 실행되지 않는다 |
| `CLIENT_ID_METADATA_READ_SCOPE` | config(Envoy 설정 생성) | `mcp:read` | `client_id`가 https 주소인 클라이언트가 요청할 수 있는 읽기 scope. 요청하면 인가 화면에서 허용할 때 함께 준다. scope 이름으로 쓸 수 없는 값, `offline_access`, `offline`, `openid`, 쓰기 scope와 같은 값이면 실행되지 않는다 |
| `CLIENT_ID_METADATA_WRITE_SCOPE` | config(Envoy 설정 생성) | `mcp:write` | `client_id`가 https 주소인 클라이언트가 요청할 수 있는 쓰기 scope. 요청해도 사용자가 인가 화면에서 켰을 때만 준다. scope 이름으로 쓸 수 없는 값, `offline_access`, `offline`, `openid`, 읽기 scope와 같은 값이면 실행되지 않는다 |
| `CONSENT_UI_URL` | 인가 서비스 | 없음 | 인가 화면이 필요한 클라이언트의 인가 요청에서 브라우저를 보낼 인가 화면 주소(http 또는 https). 인가 서비스가 쿼리 문자열에 `consent_challenge`를 추가해 이 주소로 303 응답한다. 설정하지 않으면 그런 인가 요청을 `access_denied`로 거부한다. `skip_consent` 클라이언트의 인가 요청에는 사용하지 않는다. http, https 주소가 아니면 실행되지 않는다 |
