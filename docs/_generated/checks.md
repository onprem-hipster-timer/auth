<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 순서 | 단계 | 대상 요청과 처리 | 거절 응답 | 설정 환경 변수 |
| --- | --- | --- | --- | --- |
| 1 | 요청 한도 | `/identity/` 아래 요청 가운데 셀프서비스 제출 경로의 GET과, 설정 제출을 뺀 POST·PUT·PATCH·DELETE. 메서드와 클라이언트 IP마다 센다. 세는 값을 둔 저장소를 쓸 수 없어도 거절한다 | 429, 502 | `RATE_LIMIT_ENABLED` |
| 2 | 본문의 표현 | 셀프서비스 제출 경로로 가는 GET 밖의 제출. 본문이 JSON 객체나 폼으로 읽히지 않거나, 대소문자만 다른 키가 겹치거나, traits가 객체가 아니면 거절한다 | 400 `invalid_request_body` | 없음(늘 본다) |
| 3 | 식별자의 문자 | GET 밖의 로그인·가입·인증·복구 제출. 식별자가 ASCII 밖의 문자를 담으면 거절한다 | 400 `invalid_identifier` | 없음(늘 본다) |
| 4 | 식별자의 요청 한도 | POST·PUT·PATCH·DELETE 로그인·가입·인증·복구 제출. 메서드, 클라이언트 IP, 제출 경로, 식별자(앞뒤 ASCII 공백을 떼고 소문자로 맞춘 값)마다 센다. 세는 값을 둔 저장소를 쓸 수 없어도 거절한다 | 429, 502 | `RATE_LIMIT_ENABLED` |
| 5 | 쿼리 문자열 | 셀프서비스 제출 경로의 모든 메서드. 쿼리 문자열의 키가 flow 하나가 아니면 거절한다(인증 경로의 GET은 code도 받는다) | 400 `invalid_request_body` | 없음(늘 본다) |
| 6 | 게스트 handle 로그인 | GET 밖의 로그인 제출. 식별자가 둘 이상이면 거절하고, 식별자가 @guest.invalid 주소면 게스트 제출로 본다 | 400 `invalid_request_body` | `GUEST_ENABLED` |
| 7 | 설정 제출의 세션 | GET 밖의 설정 제출. X-Session-Token의 세션을 Kratos whoami로 찾아, 메일 복구 코드로 만든 세션의 비밀번호 변경과 (게스트 규칙이 켜져 있으면) 게스트 세션의 profile 제출만 넘긴다. 게스트 세션의 제출은 게스트 제출로 본다. Kratos에 닿지 않거나 시간 안에 답하지 않아도 거절한다 | 403 `settings_require_email_recovery`, 502 | 없음(늘 본다) |
| 8 | 설정 제출의 요청 한도 | 앞 단계를 지난 POST·PUT·PATCH·DELETE 설정 제출. 메서드와 세션의 identity(identity id가 없으면 클라이언트 IP)마다 센다. 세는 값을 둔 저장소를 쓸 수 없어도 거절한다 | 429, 502 | `RATE_LIMIT_ENABLED` |
| 9 | Turnstile | 앞 단계들이 게스트 제출로 본 로그인·설정 제출. X-Turnstile-Token이 없거나 길이 상한을 넘거나 Turnstile을 통과하지 못하거나 이미 받은 토큰이면 guest_verification_failed로, Turnstile에 닿지 않거나 응답을 읽을 수 없으면 guest_verification_unavailable로 답한다 | 403 `guest_verification_failed`, 503 `guest_verification_unavailable` | `GUEST_ENABLED` |
| 10 | 게스트 주소 | GET 밖의 인증·복구 제출. email이 @guest.invalid 주소면 거절한다(게스트 규칙을 꺼도 본다) | 400 `address_not_accepted` | 없음(늘 본다) |
| 11 | 소셜 로그인 제출 | GET 밖의 가입·로그인 제출. method가 oidc면 traits.email을 뺀 본문으로 넘긴다. 본문을 다시 쓸 수 없으면 거절한다 | 400 `invalid_request_body` | 없음(늘 본다) |
