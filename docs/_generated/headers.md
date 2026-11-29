<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| Kratos로 전달하지 않는 요청 헤더 | 제거하는 곳 | 대상 요청 |
| --- | --- | --- |
| `cookie` | Envoy | `/identity/`로 시작하는 모든 요청 |
| `x-turnstile-token` | Envoy | `/identity/`로 시작하는 모든 요청 |
| `authorization` | Envoy | 설정 변경의 GET 이외 요청 |
| `x-forwarded-for` | policy 서비스 | `/identity/`로 시작하는 모든 요청(`KRATOS_FORWARD_HEADERS`에 지정한 헤더 제외) |
| `true-client-ip` | policy 서비스 | `/identity/`로 시작하는 모든 요청(`KRATOS_FORWARD_HEADERS`에 지정한 헤더 제외) |
| `x-real-ip` | policy 서비스 | `/identity/`로 시작하는 모든 요청(`KRATOS_FORWARD_HEADERS`에 지정한 헤더 제외) |
| `cf-connecting-ip` | policy 서비스 | `/identity/`로 시작하는 모든 요청(`KRATOS_FORWARD_HEADERS`에 지정한 헤더 제외) |
| `cf-ipcity` | policy 서비스 | `/identity/`로 시작하는 모든 요청(`KRATOS_FORWARD_HEADERS`에 지정한 헤더 제외) |
| `cf-ipcountry` | policy 서비스 | `/identity/`로 시작하는 모든 요청(`KRATOS_FORWARD_HEADERS`에 지정한 헤더 제외) |
