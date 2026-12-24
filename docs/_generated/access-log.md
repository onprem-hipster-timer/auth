<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 필드 | 값 | Envoy 형식 |
| --- | --- | --- |
| `listener` | 리스너 이름(공개 리스너 `ingress`, 관리 리스너 `admin`, 훅 리스너 `kratos_hook`, 클라이언트 정보 리스너 `client_metadata`, DNS over HTTPS 리스너 `doh`) | 고정 값 |
| `time` | 요청을 받기 시작한 시각(UTC, 밀리초) | `%START_TIME(%Y-%m-%dT%H:%M:%S.%3fZ)%` |
| `method` | 메서드 | `%REQ(:METHOD)%` |
| `path` | 클라이언트가 보낸 경로. 쿼리 문자열은 남기지 않는다 | `%DYNAMIC_METADATA(auth.access_log:path)%` |
| `status` | 응답 상태 | `%RESPONSE_CODE%` |
| `client` | Envoy가 정한 클라이언트 주소 | `%DOWNSTREAM_REMOTE_ADDRESS_WITHOUT_PORT%` |
| `request_id` | Envoy가 만든 X-Request-Id. Kratos와 Hydra의 로그에도 같은 값이 남는다 | `%REQ(X-REQUEST-ID)%` |
| `duration_ms` | 요청을 받기 시작해 응답을 다 보내기까지 걸린 밀리초 | `%DURATION%` |
| `response_flags` | Envoy의 응답 플래그(예: 요청 제한 RL, 대상 연결 실패 UF). 없으면 - | `%RESPONSE_FLAGS%` |
| `upstream_cluster` | 요청을 전달한 대상(kratos, hydra, consent 등). Envoy가 직접 답했으면 - | `%UPSTREAM_CLUSTER%` |
