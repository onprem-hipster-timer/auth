<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 요청 | 보내는 때 | 시간 상한 | 닿지 않거나 늦으면 |
| --- | --- | --- | --- |
| `GET http://127.0.0.1:4433/sessions/whoami`(X-Session-Token) | GET 밖의 설정 제출 | 연결 3초, 응답 15초 | 제출을 넘기지 않는다 |
| `POST <TURNSTILE_VERIFY_URL>`(secret, response 폼) | 게스트 제출 | 연결 3초, 응답 5초 | 제출을 넘기지 않는다 |
| `GET http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token`(Metadata-Flavor: Google) 다음 `POST https://run.googleapis.com/v2/<KRATOS_COURIER_JOB>:run` | 메일을 큐에 넣는 POST에 Kratos가 200이나 303으로 답했을 때(`KRATOS_COURIER_JOB`가 있을 때만) | 둘을 합쳐 10초 | 로그를 남기고 응답은 그대로 내보낸다 |
