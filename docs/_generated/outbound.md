<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 호출 | 호출 시점 | 제한 시간 | 실패 시 처리 |
| --- | --- | --- | --- |
| `GET http://127.0.0.1:4433/sessions/whoami`(X-Session-Token, Cookie) | 설정 변경의 GET 이외 요청 | 연결 3초, 응답 15초 | 요청을 전달하지 않음 |
| `GET http://127.0.0.1:4433/sessions/whoami`(Kratos 응답의 Set-Cookie로 만든 Cookie) | 로그인, 회원 가입 POST 요청에 Kratos가 Set-Cookie와 함께 422(`browser_location_change_required`)로 응답했을 때 | 연결 3초, 응답 15초 | 로그를 남기고 접근 기록 없이 응답을 그대로 전달 |
| 동의 서비스의 `http://127.0.0.1:4445/admin/oauth2/auth/requests/consent`(조회, 수락, 거부), `GET http://127.0.0.1:4434/admin/identities/<subject>`, `GET http://127.0.0.1:4433/sessions/whoami`(X-Session-Token, Cookie) | `/consent` 요청 | 연결 3초, 요청 하나의 호출 전체 10초 | 502로 응답 |
| 동의 서비스의 `GET http://127.0.0.1:4434/admin/identities/<subject>` | Hydra의 리프레시 토큰 갱신(`POST /hooks/refresh-token`) | 연결을 포함한 호출 전체 2초 | 502로 응답(Hydra는 두 번 더 요청한 뒤 토큰 요청에 500 `server_error`로 응답), identity가 없거나(404) `state`가 `active`가 아니면 403으로 응답(Hydra는 토큰 요청에 403 `access_denied`로 응답) |
| `POST <TURNSTILE_VERIFY_URL>`(secret, response 폼) | 게스트 요청 | 연결 3초, 응답 5초 | 요청을 전달하지 않음 |
| `POST <MAIL_SUBMIT_HOOK_URL>`(본문 `{}`, `MAIL_SUBMIT_HOOK_HEADER` 헤더 포함) | 메일 발송이 필요한 POST 요청에 Kratos가 200 또는 303으로 응답했을 때(`MAIL_SUBMIT_HOOK_URL` 설정 시) | 10초 | 로그를 남기고 응답은 그대로 전달 |
