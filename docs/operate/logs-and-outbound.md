# 로그와 바깥 호출

policy 서비스는 접근 기록을 표준 출력에, 그 밖의 로그를 표준 오류에 한 줄씩 씁니다. 바깥으로는 Kratos whoami를 부르고, 선택 기능을 켜면 Turnstile siteverify와 메일 제출 훅 URL을 부릅니다.

## 접근 기록

로그인·가입 POST에 Kratos가 200으로 답하면 policy 서비스는 표준 출력에 JSON 한 줄을 씁니다. 응답은 바꾸지 않습니다.

```json
{"audit":"account_access","event":"login","identity_id":"9dbffebd-0c29-484f-a914-4cd7a9d98e7d","ip":"203.0.113.5","at":"2026-11-29T13:53:55.609861+00:00"}
```

| 필드 | 값 |
| --- | --- |
| `audit` | 늘 `account_access` |
| `event` | 로그인은 `login`, 가입은 `registration` |
| `identity_id` | 응답 본문의 `session.identity.id`, 없으면 `identity.id` |
| `ip` | 클라이언트 주소([앞단 프록시가 줄 것](architecture.md#앞단-프록시가-줄-것)). 없으면 `null` |
| `at` | UTC 시각. 마이크로초가 0이 아니면 여섯 자리를 붙이고, 오프셋은 `+00:00` |

응답 본문에서 identity id를 읽을 수 없으면 기록하지 않습니다. policy 서비스는 응답 본문을 Envoy의 버퍼 한도까지만 받습니다. 그보다 큰 응답은 기록하지 않고 그대로 내보냅니다. 이메일 같은 다른 값은 넣지 않습니다.

## 그 밖의 로그

표준 오류에는 Go `log` 형식(날짜, 시각, 메시지)으로 다음 일을 남깁니다.

- 요청 한도를 넘은 제출을 거절함(넘은 한도를 함께 적음)
- 설정 제출의 세션을 찾으려는데 Kratos 공개 API에 닿지 않음
- 메일 복구 세션이 아닌 설정 제출을 거절함
- 이미 받은 Turnstile 토큰을 거절함
- Turnstile 확인을 할 수 없음(메서드와 경로를 함께 적음)
- 메일 제출 훅 요청 실패
- 접근 기록 쓰기 실패
- 시작 실패(환경 변수를 읽을 수 없음, 게스트 규칙에 필요한 값이 없음, 주소를 열 수 없음)

## 바깥으로 보내는 요청

{% include-markdown "../_generated/outbound.md" %}

세 요청 모두 리다이렉트를 따라가지 않습니다.

### Kratos whoami

같은 네임스페이스의 Kratos 공개 API로 보냅니다. 클라이언트가 보낸 `X-Session-Token`을 그대로 담고, 인증 정보는 따로 필요 없습니다.

### Turnstile siteverify(선택)

게스트 규칙을 켰을 때만 보냅니다. `TURNSTILE_VERIFY_URL`에 `secret`(`TURNSTILE_SECRET_KEY`)과 `response`(토큰)를 폼으로 POST합니다. 클라이언트 IP는 보내지 않습니다. policy 서비스에서 그 주소로 나가는 연결이 열려 있어야 합니다.

200 응답의 JSON `success`가 `true`면 통과입니다. 닿지 않거나, 200이 아니거나, `success`가 bool이 아니면 확인할 수 없음으로 봅니다.

### 메일 제출 훅(선택)

`MAIL_SUBMIT_HOOK_URL`이 있을 때만 보냅니다. 가입, 인증, 복구, 설정 POST에 Kratos가 200이나 303으로 답하면 그 URL로 본문 `{}`인 POST를 한 번 보내고, `MAIL_SUBMIT_HOOK_HEADER`가 있으면 그 헤더를 붙입니다. 2xx가 아닌 응답은 실패입니다. 실패하면 `메일 제출 훅 요청 실패:`로 시작하는 줄을 남기고 클라이언트 응답은 바꾸지 않습니다.

!!! note "응답은 훅 요청을 기다립니다"
    policy 서비스는 훅 요청이 끝난 뒤에 Kratos 응답을 내보냅니다. 훅이 늦으면 그만큼 클라이언트 응답이 늦고, 위 표의 상한을 넘으면 실패로 끝냅니다.
