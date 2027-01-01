<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 변수 | 필수 | 기본값 | 설명 |
| --- | --- | --- | --- |
| `AUTH_LISTEN` | 예 | 없음 | Envoy가 요청을 받을 호스트 주소와 포트(예: 0.0.0.0:80). 외부에 여는 포트는 이것 하나뿐이다 |
| `AUTH_PUBLIC_URL` | 예 | 없음 | 클라이언트가 접속하는 외부 주소. https로 시작해야 하며 끝에 슬래시를 붙이지 않는다(예: https://auth.example.com) |
| `POLICY_IMAGE` | 예 | 없음 | policy 서비스 이미지(ko로 빌드한 이미지 이름) |
| `DATABASE_URL` | 예 | 없음 | 데이터베이스 서버의 주소와 계정. 데이터베이스 이름과 ? 뒤의 옵션은 넣지 않는다(예: postgres://user:password@host:5432). 서비스별 계정을 지정하면 계정 없이 적는다(예: postgres://host:5432) |
| `DATABASE_OPTIONS` | 아니요 | 없음 | 연결 옵션. ? 없이 쿼리 문자열로 적는다(예: sslmode=require). 비워 두면 붙이지 않는다 |
| `KRATOS_DATABASE` | 아니요 | `kratos` | Kratos가 쓰는 데이터베이스 이름. HYDRA_DATABASE와 달라야 한다 |
| `HYDRA_DATABASE` | 아니요 | `hydra` | Hydra가 쓰는 데이터베이스 이름. KRATOS_DATABASE와 달라야 한다 |
| `KRATOS_DATABASE_USER` | 아니요 | 없음 | Kratos의 데이터베이스 사용자(퍼센트 인코딩). 서비스별 계정 네 값은 모두 지정하거나 모두 비운다. 비워 두면 DATABASE_URL의 계정을 쓴다 |
| `KRATOS_DATABASE_PASSWORD` | 아니요 | 없음 | Kratos의 데이터베이스 비밀번호(퍼센트 인코딩, 예: p@ss+1 → p%40ss%2B1) |
| `HYDRA_DATABASE_USER` | 아니요 | 없음 | Hydra의 데이터베이스 사용자(퍼센트 인코딩). 서비스별 계정 네 값은 모두 지정하거나 모두 비운다. 비워 두면 DATABASE_URL의 계정을 쓴다 |
| `HYDRA_DATABASE_PASSWORD` | 아니요 | 없음 | Hydra의 데이터베이스 비밀번호(퍼센트 인코딩, 예: p@ss+1 → p%40ss%2B1) |
| `KRATOS_SECRETS_DEFAULT` | 예 | 없음 | Kratos 기본 비밀 값(16자 이상) |
| `KRATOS_SECRETS_COOKIE` | 예 | 없음 | Kratos 쿠키 서명용 비밀 값(16자 이상) |
| `KRATOS_SECRETS_CIPHER` | 예 | 없음 | Kratos 암호화용 비밀 값(정확히 32자) |
| `HYDRA_SECRETS_SYSTEM` | 예 | 없음 | Hydra 시스템 비밀 값(16자 이상) |
| `ACCESS_TOKEN_TTL` | 아니요 | `10m` | 액세스 토큰과 ID 토큰의 유효 시간. 삭제한 계정의 액세스 토큰은 이 시간이 지날 때까지 서명 검증을 통과한다 |
| `REFRESH_TOKEN_TTL` | 아니요 | `720h` | 리프레시 토큰의 유효 시간. 마지막 갱신부터 이 시간 동안 다시 갱신하지 않으면 다시 로그인해야 한다 |
| `KRATOS_SMTP_URI` | 예 | 없음 | Kratos가 인증, 복구 메일을 발송할 SMTP 서버(예: smtps://user:password@smtp.example.com:465/) |
| `KRATOS_LOGIN_UI_URL` | 아니요 | 없음 | 로그인 화면 주소. Hydra가 인가 요청에서 브라우저를 보내는 주소로도 사용한다. 비워 두면 AUTH_PUBLIC_URL/을 사용한다 |
| `KRATOS_REGISTRATION_UI_URL` | 아니요 | 없음 | 회원 가입 화면 주소. 비워 두면 AUTH_PUBLIC_URL/을 사용한다 |
| `KRATOS_VERIFICATION_UI_URL` | 아니요 | 없음 | 이메일 인증 화면 주소. 비워 두면 AUTH_PUBLIC_URL/을 사용한다 |
| `KRATOS_RECOVERY_UI_URL` | 아니요 | 없음 | 계정 복구 화면 주소. 비워 두면 AUTH_PUBLIC_URL/을 사용한다 |
| `KRATOS_SETTINGS_UI_URL` | 아니요 | 없음 | 설정 변경 화면 주소. 비워 두면 AUTH_PUBLIC_URL/을 사용한다 |
| `KRATOS_ERROR_UI_URL` | 아니요 | 없음 | 오류 화면 주소. 비워 두면 AUTH_PUBLIC_URL/을 사용한다 |
| `CONSENT_UI_URL` | 아니요 | 없음 | 인가 화면이 필요한 클라이언트의 인가 화면 주소. 비워 두면 그런 클라이언트의 인가 요청은 거부된다. client_id가 https 주소인 클라이언트의 로그아웃도 이 화면에서 확인한다 |
| `HEALTH_READY_TIMEOUT` | 아니요 | `5s` | /health/ready에서 Envoy가 Kratos와 Hydra 각각의 응답을 기다리는 시간(예: 5s, 1500ms). 요청 하나는 이 값의 두 배까지 걸릴 수 있다. 0보다 길고 30초 이하여야 한다 |
| `TRUSTED_PROXY_HOPS` | 아니요 | `0` | Envoy 앞에서 X-Forwarded-For에 연결한 상대의 주소를 덧붙이는 프록시의 수(0부터 10까지). X-Forwarded-For를 오른쪽부터 세어 1이면 맨 오른쪽 항목, 2이면 그 왼쪽 항목을 클라이언트 주소로 사용한다(요청 제한, 접근 로그). 0이면 Envoy에 연결한 상대의 주소를 사용한다 |
| `RATE_LIMIT_ENABLED` | 아니요 | `true` | 요청 제한 사용 여부 |
| `RATE_LIMIT_PER_IP` | 아니요 | `60` | Envoy가 세는 클라이언트 IP별 요청 제한의 허용 횟수 |
| `RATE_LIMIT_PER_IDENTIFIER` | 아니요 | `5` | Envoy가 세는 제출 경로, 식별자별 요청 제한의 허용 횟수(클라이언트 IP와 상관없이 센다) |
| `RATE_LIMIT_WINDOW_SECONDS` | 아니요 | `60` | 요청 제한의 집계 기간(초). 두 요청 제한에 함께 적용한다 |
| `CLIENT_ID_METADATA_ENABLED` | 아니요 | `false` | client_id가 https 주소인 클라이언트를 그 주소의 Client ID Metadata Document로 받을지 여부 |
| `CLIENT_ID_METADATA_PROXY` | 아니요 | `127.0.0.1:4750` | Client ID Metadata Document와 클라이언트의 키(jwks_uri)를 가져올 때 거치는 HTTP CONNECT 프록시의 IP 주소:포트. 기본값은 smokescreen 서비스가 받는 주소다 |
| `CLIENT_ID_METADATA_RESOLVER` | 아니요 | 없음 | Client ID Metadata Document 주소와 그 문서의 jwks_uri 주소의 호스트 이름을 푸는 DNS over HTTPS 주소(https). 비워 두면 시스템의 이름 풀이를 사용한다 |
| `CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER` | 아니요 | 없음 | 최근 등록한 도메인에는 주소로 답하지 않는 DNS over HTTPS resolver의 주소(https). 설정하면 인가 화면에 client_id의 도메인이 최근 등록한 도메인인지 알린다. 비워 두면 묻지 않는다 |
| `CLIENT_ID_METADATA_FAILURE_GRACE` | 아니요 | `24h` | 문서를 마지막으로 읽은 때부터 세는 유예 기간 |
| `CLIENT_ID_METADATA_MAX_STALE_AGE` | 아니요 | `168h` | 일시적으로 문서를 받지 못할 때 등록한 값을 쓰는 기간의 상한. 유예 기간 이상으로 지정한다 |
| `CLIENT_ID_METADATA_TRUSTED_CLIENTS` | 아니요 | 없음 | 인가 화면이 클라이언트 이름을 보여 주는 client_id 주소(쉼표로 구분). 비워 두면 모든 클라이언트를 확인되지 않은 앱으로 보여 준다 |
| `CLIENT_ID_METADATA_READ_SCOPE` | 아니요 | `mcp:read` | client_id가 https 주소인 클라이언트가 요청할 수 있는 읽기 scope |
| `CLIENT_ID_METADATA_WRITE_SCOPE` | 아니요 | `mcp:write` | client_id가 https 주소인 클라이언트가 요청할 수 있는 쓰기 scope. 사용자가 인가 화면에서 켰을 때만 준다 |
| `CLIENT_ID_METADATA_OPT_IN_SCOPES` | 아니요 | 없음 | client_id가 https 주소인 클라이언트가 요청할 수 있는 선택 scope(쉼표로 구분). 사용자가 인가 화면에서 하나씩 켰을 때만 준다 |
| `CLIENT_ID_METADATA_RESOURCES` | 아니요 | 없음 | client_id가 https 주소인 클라이언트가 인가 요청의 resource로 지정할 수 있는 값(쉼표로 구분). 리소스 서버가 공개하는 resource 값과 글자 그대로 같아야 한다. 비워 두면 이 클라이언트의 인가 요청은 모두 거부된다 |
| `MAIL_SUBMIT_HOOK_URL` | 아니요 | 없음 | 메일 발송이 필요한 요청이 성공했을 때 호출할 URL |
| `MAIL_SUBMIT_HOOK_HEADER` | 아니요 | 없음 | 메일 제출 훅 요청에 추가할 헤더("이름: 값" 형식) |
| `GUEST_ENABLED` | 아니요 | `false` | 게스트 기능 사용 여부. true로 설정하면 TURNSTILE_SECRET_KEY가 필요하다 |
| `SECOND_FACTOR_ENABLED` | 아니요 | `false` | 2단계 인증(TOTP, 복구 코드) 사용 여부. true로 설정하면 TURNSTILE_SECRET_KEY가 필요하다. CLIENT_ID_METADATA_ENABLED=true에는 true가 필요하다 |
| `SECOND_FACTOR_EXEMPT_IDENTITIES` | 아니요 | 없음 | client_id가 https 주소인 클라이언트의 인가에 2단계 인증을 요구하지 않는 회원의 Kratos identity id(UUID, 쉼표로 구분). 비워 두면 모든 회원에게 요구한다 |
| `KRATOS_GUEST_SCHEMA_ID` | 아니요 | `guest` | 게스트 계정의 Kratos identity schema id |
| `TURNSTILE_SECRET_KEY` | 아니요 | 없음 | Turnstile 비밀 키 |
| `TURNSTILE_VERIFY_URL` | 아니요 | 없음 | Turnstile 토큰 검증 주소. 비워 두면 기본 주소를 사용한다 |
| `ORIGIN_HEADER_NAME` | 아니요 | 없음 | 앞단 프록시가 모든 요청에 붙이는 헤더의 이름. 설정하면 이 헤더가 없거나 값이 다른 요청에 403으로 응답한다(/health/alive, /health/ready 제외) |
| `ORIGIN_HEADER_VALUE` | 아니요 | 없음 | ORIGIN_HEADER_NAME 헤더에 요구하는 값 |
| `CORS_ALLOWED_ORIGINS` | 아니요 | 없음 | 교차 출처 요청을 허용할 웹 클라이언트의 출처(쉼표로 구분, 예: https://app.example.com). 비워 두면 CORS 헤더를 추가하지 않는다 |
| `AUTH_ADMIN_LISTEN` | 아니요 | 없음 | 관리 리스너를 열 호스트 주소와 포트(예: 10.0.0.5:8081, 내부 네트워크 주소). 비워 두면 열지 않는다 |
| `ADMIN_JWT_ISSUER` | 아니요 | 없음 | 공개 포트의 관리 경로가 요구하는 토큰의 iss. 아래 네 값을 모두 설정하면 관리 경로를 사용할 수 있다 |
| `ADMIN_JWT_JWKS_URI` | 아니요 | 없음 | 관리 경로 토큰의 서명 키를 받을 JWKS 주소 |
| `ADMIN_JWT_AUDIENCE` | 아니요 | 없음 | 관리 경로 토큰의 aud에 있어야 하는 값 |
| `ADMIN_JWT_SUBJECTS` | 아니요 | 없음 | 관리 경로를 호출할 수 있는 토큰의 sub(쉼표로 구분) |
| `KRATOS_HOOK_URL` | 아니요 | 없음 | Kratos가 게스트 로그인 직후와 설정 변경 저장 전에 호출할 애플리케이션 훅 주소의 기준. 비워 두면 호출하지 않는다 |
| `KRATOS_HOOK_AUDIENCE` | 아니요 | 없음 | 훅 요청 토큰의 aud. KRATOS_HOOK_URL을 설정하면 필요하다. 애플리케이션 API가 검증하는 audience와 다른 값을 지정한다 |
| `KRATOS_HOOK_CLIENT_ID` | 아니요 | `kratos-hook` | 훅 요청 토큰을 발급받는 OAuth 2.0 클라이언트의 id이자 토큰의 sub |
