<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 호출 | 호출 시점 | 제한 시간 | 실패 시 처리 |
| --- | --- | --- | --- |
| `GET http://127.0.0.1:4433/sessions/whoami`(X-Session-Token, Cookie) | 설정 변경의 GET 이외 요청 | 연결 3초, 응답 15초 | 요청을 전달하지 않음 |
| 인가 서비스의 `http://127.0.0.1:4445/admin/oauth2/auth/requests/consent`(조회, 수락, 거부), `GET http://127.0.0.1:4434/admin/identities/<subject>`, `GET http://127.0.0.1:4433/sessions/whoami`(X-Session-Token, Cookie) | `/consent` 요청 | 연결 3초, 요청 하나의 호출 전체 10초 | 502로 응답 |
| 인가 서비스의 `GET http://127.0.0.1:4434/admin/identities/<subject>` | Hydra의 리프레시 토큰 갱신(`POST /hooks/refresh-token`) | 연결을 포함한 호출 전체 2초 | 502로 응답(Hydra는 두 번 더 요청한 뒤 토큰 요청에 500 `server_error`로 응답), identity가 없거나(404) `state`가 `active`가 아니면 403으로 응답(Hydra는 토큰 요청에 403 `access_denied`로 응답) |
| `POST <TURNSTILE_VERIFY_URL>`(secret, response 폼) | 게스트 요청 | 연결 3초, 응답 5초 | 요청을 전달하지 않음 |
| `POST <MAIL_SUBMIT_HOOK_URL>`(본문 `{}`, `MAIL_SUBMIT_HOOK_HEADER` 헤더 포함) | 메일 발송이 필요한 POST 요청에 Kratos가 200 또는 303으로 응답했을 때(`MAIL_SUBMIT_HOOK_URL` 설정 시) | 10초 | 로그를 남기고 응답은 그대로 전달 |
| `GET <client_id>`(Client ID Metadata Document, `CLIENT_ID_METADATA_PROXY`의 프록시를 거침) | `client_id`가 `https://` 주소인 인가 요청 중 기억한 문서가 없을 때(`CLIENT_ID_METADATA_ENABLED` 설정 시) | 연결 3초, 전체 5초 | 요청을 전달하지 않고 503 또는 400 `invalid_client`로 응답 |
| `POST <CLIENT_ID_METADATA_RESOLVER>`(DNS over HTTPS, A와 AAAA 질의 하나씩) | `GET <client_id>`를 보내기 전(`CLIENT_ID_METADATA_RESOLVER` 설정 시) | 질의 둘을 합쳐 3초 | 요청을 전달하지 않고 503 또는 400 `invalid_client`로 응답 |
| 인가 서비스의 `GET http://127.0.0.1:4433/health/ready`, `GET http://127.0.0.1:4444/health/ready`, policy 서비스와 hook-client(`KRATOS_HOOK_URL` 설정 시)의 gRPC 상태 확인, Smokescreen 연결(`CLIENT_ID_METADATA_ENABLED` 설정 시) | `/health/ready` 요청. 확인하는 동안 온 요청은 그 확인의 결과를 받음 | 모두 합쳐 `HEALTH_READY_TIMEOUT`(기본 5초) | 503 `{"errors":{"<대상>":"<이유>"}}`로 응답 |
| `http://127.0.0.1:4445/admin/clients`(조회, 생성, 수정) | 문서를 새로 받았고 마지막으로 맞춘 Hydra 클라이언트와 다를 때(`CLIENT_ID_METADATA_ENABLED` 설정 시) | 연결 3초, 응답 5초 | 요청을 전달하지 않고 503 또는 400 `invalid_client`로 응답 |
