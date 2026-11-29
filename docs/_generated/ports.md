<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 프로세스 | 받는 주소 | 받는 요청 |
| --- | --- | --- |
| Envoy | `0.0.0.0:8080` | 클라이언트의 HTTP 요청 전부 |
| policy 서비스 | `127.0.0.1:9000` | Envoy의 ext_proc gRPC(HTTP/2) |
| Kratos 공개 API | `127.0.0.1:4433` | `/identity/`로 시작하는 요청(접두사를 뗀 경로), policy 서비스의 `http://127.0.0.1:4433/sessions/whoami` |
| Hydra 공개 API | `127.0.0.1:4444` | 그 밖의 요청(경로 그대로) |
