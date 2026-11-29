<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 이름 | 기본값 | 효과 |
| --- | --- | --- |
| `KRATOS_COURIER_JOB` | 없음 | Cloud Run 잡 이름(예: `projects/<project>/locations/<region>/jobs/kratos-courier`). 있으면 메일 제출이 성공할 때 그 잡의 실행을 요청한다. 비어 있으면 요청하지 않는다 |
| `RATE_LIMIT_ENABLED` | `true` | `strconv.ParseBool`로 읽는다. false면 요청 한도를 세지 않는다. 비어 있으면 기본값이고, 읽을 수 없는 값이면 시작하지 않는다 |
| `GUEST_ENABLED` | `false` | `strconv.ParseBool`로 읽는다. true면 게스트 규칙을 켠다. 비어 있으면 기본값이고, 읽을 수 없는 값이면 시작하지 않는다 |
| `KRATOS_GUEST_SCHEMA_ID` | `guest` | 게스트 규칙을 켰을 때 게스트로 보는 Kratos identity schema id. 빈 값으로 두면 시작하지 않는다 |
| `TURNSTILE_SECRET_KEY` | 없음 | 게스트 규칙을 켰을 때 Turnstile siteverify에 보내는 비밀 키. 게스트 규칙을 켰는데 비어 있으면 시작하지 않는다 |
| `TURNSTILE_VERIFY_URL` | `https://challenges.cloudflare.com/turnstile/v0/siteverify` | 게스트 규칙을 켰을 때 Turnstile 토큰을 확인하는 siteverify 주소 |
