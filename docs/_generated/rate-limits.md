<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 집계 단위 | 세는 곳 | 대상 요청 | 기본 허용 횟수 | 환경 변수 |
| --- | --- | --- | --- | --- |
| 메서드, 클라이언트 IP | Envoy | `/identity/` 하위 요청 중 셀프서비스 제출 경로(대소문자 구분 없음, 끝 슬래시 허용)의 GET 요청과 모든 경로의 POST·PUT·PATCH·DELETE 요청(설정 변경 포함), ASCII 밖의 문자가 있는 경로의 GET 요청. 관리 경로는 세지 않는다. policy 서비스에 묻기 전에 센다 | IP마다 60회까지 연달아, 60초마다 60회씩 고르게 다시 채움 | `RATE_LIMIT_PER_IP`, `RATE_LIMIT_WINDOW_SECONDS` |
| 메서드, 클라이언트 IP, 제출 경로, 식별자 | policy 서비스 | 식별자별 요청 제한 단계(검사 순서 표) | 60초당 5회 | `RATE_LIMIT_PER_IDENTIFIER`, `RATE_LIMIT_WINDOW_SECONDS` |
