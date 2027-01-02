<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 호출 | 호출 시점 | 제한 시간 | 실패 시 처리 |
| --- | --- | --- | --- |
| `GET http://127.0.0.1:4433/sessions/whoami`(X-Session-Token, Cookie) | 설정 변경의 GET 이외 요청 | 연결 3초, 응답 15초 | 요청을 전달하지 않음 |
| 인가 서비스의 `http://127.0.0.1:4445/admin/oauth2/auth/requests/consent`(조회, 수락, 거부), `GET http://127.0.0.1:4434/admin/identities/<subject>`, `GET http://127.0.0.1:4433/sessions/whoami`(X-Session-Token, Cookie) | `/consent` 요청 | 연결 3초, 요청 하나의 호출 전체 10초 | 502로 응답 |
| 인가 서비스의 `GET http://127.0.0.1:4434/admin/identities/<subject>` | Hydra의 리프레시 토큰 갱신(`POST /hooks/refresh-token`) | 연결을 포함한 호출 전체 2초 | 502로 응답(Hydra는 두 번 더 요청한 뒤 토큰 요청에 500 `server_error`로 응답), identity가 없거나(404) `state`가 `active`가 아니면 403으로 응답(Hydra는 토큰 요청에 403 `access_denied`로 응답) |
| `POST <TURNSTILE_VERIFY_URL>`(secret, response 폼) | 게스트 요청 | 연결 3초, 응답 5초 | 요청을 전달하지 않음 |
| `POST <MAIL_SUBMIT_HOOK_URL>`(본문 `{}`, `MAIL_SUBMIT_HOOK_HEADER` 헤더 포함) | 메일 발송이 필요한 POST 요청에 Kratos가 200 또는 303으로 응답했을 때(`MAIL_SUBMIT_HOOK_URL` 설정 시) | 10초 | 로그를 남기고 응답은 그대로 전달 |
| `GET <client_id>`(Client ID Metadata Document, Envoy 클라이언트 정보 리스너와 `CLIENT_ID_METADATA_PROXY`의 프록시를 거침) | `client_id`가 `https://` 주소인 인가 요청이나 토큰 요청 중 기억한 문서가 없을 때(`CLIENT_ID_METADATA_ENABLED` 설정 시) | 연결 3초, 전체 5초 | 인가 요청은 전달하지 않고 503 또는 400 `invalid_client`로 응답. 토큰 요청은 정한 기간까지 등록된 값으로 전달 |
| `POST <CLIENT_ID_METADATA_RESOLVER>`(DNS over HTTPS, Smokescreen의 A와 AAAA 질의, Envoy DNS over HTTPS 리스너를 거침) | Smokescreen이 `client_id`나 `jwks_uri`의 호스트에 연결할 때(`CLIENT_ID_METADATA_RESOLVER` 설정 시) | 질의 하나마다 3초 | Smokescreen에 SERVFAIL로 답하고, Smokescreen은 연결하지 않음 |
| `POST <CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER>`(DNS over HTTPS, `client_id` 호스트의 A와 AAAA 질의, Envoy DNS over HTTPS 리스너를 거침) | 문서를 새로 받았을 때(`CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER` 설정 시) | 두 질의를 합해 3초 | 최근 등록한 도메인인지 확인하지 못한 것으로 두고 인가 요청을 계속 처리함 |
| Hydra의 `GET <jwks_uri>`(Envoy 클라이언트 정보 리스너와 `CLIENT_ID_METADATA_PROXY`의 프록시를 거침) | `private_key_jwt`를 쓰는 URL `client_id` 클라이언트의 토큰 요청에서 Hydra가 기억한 키가 없거나 맞는 키가 없을 때(`CLIENT_ID_METADATA_ENABLED` 설정 시) | 연결을 포함한 요청 하나 2초 | 토큰 요청에 500 `server_error`로 응답(응답을 받지 못했거나 429이거나 501이 아닌 5xx이면 Hydra가 두 번까지 더 요청한 뒤) |
| `http://127.0.0.1:4445/admin/clients`(조회, 생성, 수정, 삭제) | 문서를 새로 받으려 할 때. 문서를 확인하지 못하는 클라이언트는 지움(`CLIENT_ID_METADATA_ENABLED` 설정 시) | 연결 3초, 응답 5초 | 인가 요청은 전달하지 않고 503 또는 400 `invalid_client`로 응답. 토큰 요청은 503 `temporarily_unavailable`로 응답 |
