<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 상태 | 본문 |
| --- | --- |
| 400 | `{"error":{"id":"invalid_request_body","code":400,"status":"Bad Request","reason":"요청 본문을 읽을 수 없습니다."}}` |
| 400 | `{"error":{"id":"invalid_method","code":400,"status":"Bad Request","reason":"method가 없거나 이 요청에 쓸 수 없는 값입니다."}}` |
| 400 | `{"error":{"id":"undefined_field","code":400,"status":"Bad Request","reason":"method가 받지 않는 필드입니다: <필드 이름>"}}` |
| 400 | `{"error":{"id":"invalid_field_type","code":400,"status":"Bad Request","reason":"필드의 값 형식이 맞지 않습니다: <필드 이름>(<형식>)"}}` |
| 400 | `{"error":{"id":"invalid_identifier","code":400,"status":"Bad Request","reason":"로그인 식별자와 이메일에는 ASCII 문자만 쓸 수 있습니다."}}` |
| 403 | `{"error":{"id":"settings_require_email_recovery","code":403,"status":"Forbidden","reason":"비밀번호는 메일로 받은 코드로 본인 확인을 마친 뒤에만 바꿀 수 있습니다."}}` |
| 403 | `{"error":{"id":"guest_handle_immutable","code":403,"status":"Forbidden","reason":"게스트 계정의 handle은 변경할 수 없습니다."}}` |
| 502 | `{"detail":"Authentication service unavailable"}` |
| 403 | `{"error":{"id":"guest_verification_failed","code":403,"status":"Forbidden","reason":"확인을 통과하지 못했습니다. 다시 시도하세요."}}` |
| 503 | `{"error":{"id":"guest_verification_unavailable","code":503,"status":"Service Unavailable","reason":"확인 서비스에 연결할 수 없습니다."}}` |
| 400 | `{"error":{"id":"address_not_accepted","code":400,"status":"Bad Request","reason":"이 주소로는 인증·복구를 요청할 수 없습니다."}}` |
| 429 | `{"detail":"요청 한도를 초과했습니다. 잠시 후 다시 시도해주세요.","retry_after":<Retry-After 값>}` |
