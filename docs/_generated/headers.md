<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| Kratos로 전달하는 요청 헤더 |
| --- |
| `accept` |
| `authorization`(설정 변경의 GET 이외 요청에서는 제거) |
| `content-length` |
| `content-type` |
| `x-forwarded-host` |
| `x-forwarded-proto` |
| `x-session-token` |
| `KRATOS_FORWARD_HEADERS`에 지정한 헤더 |
