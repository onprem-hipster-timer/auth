<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 집계 단위 | 기본 허용 횟수 | 환경 변수 |
| --- | --- | --- |
| 메서드, 클라이언트 IP | 60초당 60회 | `RATE_LIMIT_PER_IP`, `RATE_LIMIT_WINDOW_SECONDS` |
| 메서드, 클라이언트 IP, 제출 경로, 식별자 | 60초당 5회 | `RATE_LIMIT_PER_IDENTIFIER`, `RATE_LIMIT_WINDOW_SECONDS` |
| 메서드, 설정 변경 세션의 identity(없으면 클라이언트 IP) | 60초당 10회 | `RATE_LIMIT_PER_IDENTITY`, `RATE_LIMIT_WINDOW_SECONDS` |
