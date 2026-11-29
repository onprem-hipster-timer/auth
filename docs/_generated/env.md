<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 이름 | 기본값 | 효과 |
| --- | --- | --- |
| `MAIL_SUBMIT_HOOK_URL` | 없음 | 메일 제출이 성공할 때 본문 `{}`인 POST를 보낼 URL. 없거나 비어 있으면 보내지 않는다. 시작할 때 확인하지 않는다. 닿지 않거나 2xx가 아니면 메일 제출이 성공할 때마다 `메일 제출 훅 요청 실패` 로그가 남고 응답은 그대로 나간다 |
| `MAIL_SUBMIT_HOOK_HEADER` | 없음 | 메일 제출 훅 요청에 붙일 헤더(`이름: 값`). 없거나 비어 있으면 붙이지 않는다. 콜론이나 이름이 없으면 시작하지 않는다 |
| `CLIENT_IP_HEADER` | 없음 | 클라이언트 주소를 담은 요청 헤더 이름. 요청 한도와 접근 기록이 그 헤더 값을 클라이언트 주소로 쓰고, 값에 쉼표가 있으면 마지막 항목을 쓴다. 없거나 비어 있으면 어떤 헤더도 믿지 않고 Envoy에 연결한 쪽 주소를 쓴다. 설정했는데 요청에 그 헤더가 없거나 마지막 항목이 비면 연결한 쪽 주소를 쓴다. 헤더 이름으로 쓸 수 없는 값이면 시작하지 않는다 |
| `KRATOS_FORWARD_HEADERS` | 없음 | 기본 목록에 더해 Kratos로 넘길 요청 헤더 이름(쉼표로 나눔, 대소문자 구분 없음). 없거나 비어 있으면 기본 목록만 넘긴다. 헤더 이름이 아니거나 가상 헤더·hop-by-hop 헤더이거나 빈 항목이 있으면 시작하지 않는다 |
| `RATE_LIMIT_ENABLED` | `true` | 요청 한도를 셀지. `strconv.ParseBool`로 읽고, 없거나 비어 있으면 기본값이다. 읽을 수 없는 값이면 시작하지 않는다 |
| `GUEST_ENABLED` | `false` | 게스트 규칙을 켤지. `strconv.ParseBool`로 읽고, 없거나 비어 있으면 기본값이다. 읽을 수 없는 값이면 시작하지 않는다 |
| `KRATOS_GUEST_SCHEMA_ID` | `guest` | 게스트 규칙을 켰을 때 게스트로 보는 Kratos identity schema id. 없으면 기본값이다. 게스트 규칙을 켰는데 빈 값으로 두면 시작하지 않는다 |
| `TURNSTILE_SECRET_KEY` | 없음 | 게스트 규칙을 켰을 때 Turnstile siteverify에 보내는 비밀 키. 기본값이 없다. 게스트 규칙을 켰는데 없거나 비어 있으면 시작하지 않는다 |
| `TURNSTILE_VERIFY_URL` | `https://challenges.cloudflare.com/turnstile/v0/siteverify` | 게스트 규칙을 켰을 때 Turnstile 토큰을 확인하는 siteverify 주소. 없으면 기본값이다. 시작할 때 확인하지 않는다. 닿지 않는 주소면 게스트 제출마다 `guest_verification_unavailable`로 답하고 `Turnstile 확인 실패` 로그가 남는다 |
