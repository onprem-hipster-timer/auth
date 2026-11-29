<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| Kratos로 넘기는 요청 헤더 |
| --- |
| `accept` |
| `authorization`(GET 밖의 설정 제출에서는 지운다) |
| `content-length` |
| `content-type` |
| `x-forwarded-host` |
| `x-forwarded-proto` |
| `x-session-token` |
| `KRATOS_FORWARD_HEADERS`에 둔 헤더 |
