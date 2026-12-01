<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 요청 헤더 | Envoy의 처리 | 대상 요청 |
| --- | --- | --- |
| `authorization` | 제거 | Kratos로 가는 설정 변경의 GET 이외 요청 |
