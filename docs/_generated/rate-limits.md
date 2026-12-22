<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 집계 단위 | 대상 요청 | 기본 허용 횟수 | 환경 변수 |
| --- | --- | --- | --- |
| 클라이언트 IP | `/identity/` 하위 요청 중 셀프서비스 제출 경로(대소문자 구분 없음, 끝 슬래시 허용)의 모든 요청, 다른 경로의 POST·PUT·PATCH·DELETE 요청, ASCII 밖의 문자가 있는 경로의 모든 요청. `CLIENT_ID_METADATA_ENABLED`를 켜면 인가 엔드포인트(`/oauth2/auth`, 끝 슬래시 하나 허용)의 모든 요청도 센다. 관리 경로는 세지 않는다. 메서드와 상관없이 같은 주소의 요청은 함께 센다. policy 서비스에 묻기 전에 센다 | IP마다 60회까지 연달아, 60초마다 60회씩 고르게 다시 채움 | `RATE_LIMIT_PER_IP`, `RATE_LIMIT_WINDOW_SECONDS` |
| 메서드, 제출 경로, 식별자 | policy 서비스의 검사를 모두 통과한 로그인, 회원 가입, 이메일 인증, 계정 복구의 POST·PUT·PATCH·DELETE 요청 중 식별자가 있는 요청. policy 서비스가 메서드, 제출 경로, 식별자(앞뒤 공백을 제거하고 소문자로 바꾼 값)의 해시를 키로 넘기고, Envoy가 키마다 센다. 클라이언트 주소와 상관없이 같은 키는 함께 센다. policy 서비스가 거부한 요청은 세지 않는다 | 식별자마다 5회까지 연달아, 60초마다 5회씩 고르게 다시 채움 | `RATE_LIMIT_PER_IDENTIFIER`, `RATE_LIMIT_WINDOW_SECONDS` |
| 모든 클라이언트 합계 | `/health/ready` 요청. Kratos와 Hydra에 묻기 전에 센다 | 5회까지 연달아, 1초마다 1회씩 다시 채움 | 없음 |
