<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| Kratos로 전달하지 않는 요청 헤더 | 제거하는 곳 | 대상 요청 |
| --- | --- | --- |
| `authorization` | Envoy | 설정 변경의 GET 이외 요청 |
