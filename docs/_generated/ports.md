<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 프로세스 | 수신 주소 | 수신하는 요청 |
| --- | --- | --- |
| Envoy | `0.0.0.0:8080` | 클라이언트의 모든 HTTP 요청 |
| policy 서비스 | `127.0.0.1:9000` | Envoy의 ext_proc gRPC(HTTP/2) |
| Kratos 공개 API | `127.0.0.1:4433` | `/identity/`로 시작하는 요청(접두사 제거), Envoy가 확인하는 `GET /health/ready`, policy 서비스의 `http://127.0.0.1:4433/sessions/whoami` |
| 인가 서비스 | `127.0.0.1:9001` | `/consent` 요청과 `/consent/`로 시작하는 요청(경로 유지), Hydra의 `POST /hooks/refresh-token`(리프레시 토큰 갱신) |
| Hydra 공개 API | `127.0.0.1:4444` | Envoy가 전달하는 Hydra 경로의 요청(경로 유지), hook-client의 토큰 요청 |
| Envoy 훅 리스너 | `127.0.0.1:8082` | Kratos의 애플리케이션 훅 요청(`KRATOS_HOOK_URL` 설정 시) |
| hook-client | `127.0.0.1:9002` | Envoy 훅 리스너의 ext_proc gRPC(HTTP/2, `KRATOS_HOOK_URL` 설정 시) |
| Envoy 클라이언트 정보 리스너 | `127.0.0.1:8083` | policy 서비스가 Client ID Metadata Document를, Hydra가 클라이언트의 키(`jwks_uri`)를 가져오는 `GET /<호스트>[:포트]/<경로>`(`CLIENT_ID_METADATA_ENABLED` 설정 시) |
| Envoy DNS over HTTPS 리스너 | `127.0.0.1:8084` | policy 서비스가 `CLIENT_ID_METADATA_RESOLVER`에 묻는 `POST /resolver`, `CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER`에 묻는 `POST /new-domain-resolver`(그 변수 설정 시) |
| Smokescreen | `127.0.0.1:4750` | Client ID Metadata Document와 클라이언트의 키를 가져오는 연결의 HTTP CONNECT 요청 |
| policy 서비스의 DNS 질의 받기 | `127.0.0.1:9003`(UDP) | Smokescreen의 이름 풀이(`CLIENT_ID_METADATA_RESOLVER` 설정 시) |
