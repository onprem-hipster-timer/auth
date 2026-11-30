<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 순서 | 단계 | 대상 요청과 처리 | 거부 응답 | 관련 환경 변수 |
| --- | --- | --- | --- | --- |
| 1 | IP별 요청 제한 | `/identity/` 하위 요청 중 셀프서비스 제출 경로의 GET 요청과, 설정 변경을 제외한 POST·PUT·PATCH·DELETE 요청. 메서드와 클라이언트 IP 단위로 집계한다. 이 단계를 통과한 요청만 집계하며, 이후 단계에서 거부된 요청도 집계에 포함된다 | 429 | `RATE_LIMIT_ENABLED` |
| 2 | 본문 형식 | 셀프서비스 제출 경로의 GET 이외 요청. 본문을 method가 정의한 필드와 값 형식으로 읽는다. JSON 객체나 폼으로 해석할 수 없거나 대소문자만 다른 키가 중복되면 invalid_request_body, method가 그 경로에 정의된 값이 아니면 invalid_method, method가 정의하지 않은 필드가 있으면 undefined_field, 값의 형식이 정의와 다르면 invalid_field_type으로 응답한다(설정 변경에서 method가 정의된 값이 아니면 설정 변경 세션 단계가 거부한다). 통과한 본문은 정의된 필드 이름으로 다시 만들어 전달한다 | 400 `invalid_request_body`, 400 `invalid_method`, 400 `undefined_field`, 400 `invalid_field_type` | 없음(항상 적용) |
| 3 | 식별자 문자 | 로그인, 회원 가입, 이메일 인증, 계정 복구의 GET 이외 요청. 식별자에 ASCII가 아닌 문자가 있으면 거부한다 | 400 `invalid_identifier` | 없음(항상 적용) |
| 4 | 식별자별 요청 제한 | 로그인, 회원 가입, 이메일 인증, 계정 복구의 POST·PUT·PATCH·DELETE 요청. 메서드, 클라이언트 IP, 제출 경로, 식별자(앞뒤 공백을 제거하고 소문자로 변환한 값) 단위로 집계한다. 이 단계를 통과한 요청만 집계하며, 이후 단계에서 거부된 요청도 집계에 포함된다 | 429 | `RATE_LIMIT_ENABLED` |
| 5 | 쿼리 문자열 | 셀프서비스 제출 경로의 모든 요청. 쿼리 문자열에 flow 이외의 키가 있으면 거부한다(이메일 인증의 GET 요청은 code도 허용) | 400 `invalid_request_body` | 없음(항상 적용) |
| 6 | 게스트 로그인 | 로그인의 GET 이외 요청. 식별자가 두 개 이상이면 거부한다. 식별자가 @guest.invalid 주소이면 게스트 요청으로 분류한다 | 400 `invalid_request_body` | `GUEST_ENABLED` |
| 7 | 설정 변경 세션 | 설정 변경의 GET 이외 요청. X-Session-Token이나 Cookie의 세션을 Kratos whoami로 조회한다. 복구 코드로 생성된 세션의 비밀번호 변경과, 게스트 기능이 활성화된 경우 게스트 세션의 profile 변경만 허용한다. 게스트 세션의 profile 변경은 traits.handle이 세션의 handle과 같을 때만 허용하고, 다르면 guest_handle_immutable로 응답한다. 게스트 세션의 요청은 게스트 요청으로 분류한다. Kratos에 연결할 수 없거나 제한 시간 안에 응답이 없는 경우에도 거부한다 | 403 `settings_require_email_recovery`, 403 `guest_handle_immutable`, 502 | 없음(항상 적용) |
| 8 | 설정 변경 요청 제한 | 앞 단계를 통과한 설정 변경의 POST·PUT·PATCH·DELETE 요청. 메서드와 세션의 identity(identity id가 없으면 클라이언트 IP) 단위로 집계한다. 이 단계를 통과한 요청만 집계하며, 이후 단계에서 거부된 요청도 집계에 포함된다 | 429 | `RATE_LIMIT_ENABLED` |
| 9 | Turnstile | 앞 단계에서 게스트 요청으로 분류된 로그인, 설정 변경 요청. X-Turnstile-Token이 없거나, 최대 길이를 초과하거나, 검증에 실패하거나, 이미 사용된 토큰이면 guest_verification_failed로 응답한다. Turnstile에 연결할 수 없거나 응답을 해석할 수 없으면 guest_verification_unavailable로 응답한다 | 403 `guest_verification_failed`, 503 `guest_verification_unavailable` | `GUEST_ENABLED` |
| 10 | 게스트 주소 | 이메일 인증, 계정 복구의 GET 이외 요청. email이 @guest.invalid 주소이면 거부한다(게스트 기능 비활성화 시에도 적용) | 400 `address_not_accepted` | 없음(항상 적용) |
| 11 | 소셜 로그인 | 회원 가입, 로그인의 GET 이외 요청. method가 oidc이면 traits.email을 제거하고 전달한다 |  | 없음(항상 적용) |
