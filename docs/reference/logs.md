# 로그

policy 서비스는 접근 기록을 표준 출력에, 그 외의 로그를 표준 오류에 한 줄씩 출력합니다.

## 접근 기록

로그인이나 회원 가입 POST 요청이 성공하면 policy 서비스는 표준 출력에 JSON 한 줄을 기록합니다. Kratos의 응답이 200이거나, `login_challenge`로 시작한 로그인의 422(`browser_location_change_required`)일 때 성공으로 봅니다.

```json
{"audit":"account_access","event":"login","identity_id":"9dbffebd-0c29-484f-a914-4cd7a9d98e7d","ip":"203.0.113.5","at":"2026-11-29T13:53:55.609861+00:00"}
```

| 필드 | 값 |
| --- | --- |
| `audit` | 항상 `account_access` |
| `event` | 로그인은 `login`, 회원 가입은 `registration` |
| `identity_id` | 응답 본문의 `session.identity.id`. 없으면 `identity.id`. 422 응답에서는 응답의 세션 쿠키로 Kratos whoami를 호출해 확인합니다 |
| `ip` | 클라이언트 주소([앞단 프록시 요구 사항](../features/proxy.md#앞단-프록시-요구-사항)). 알 수 없으면 `null` |
| `at` | UTC 시각. 오프셋은 `+00:00`으로 표기하고, 마이크로초가 0이 아니면 여섯 자리까지 표기합니다 |

응답 본문에서 identity id를 찾을 수 없으면 기록하지 않습니다. 응답 본문이 Envoy의 버퍼 크기를 초과하는 경우에도 기록하지 않으며, 응답은 그대로 전달됩니다. 이메일을 비롯한 다른 정보는 기록에 포함되지 않습니다.

## 그 외의 로그

표준 오류에는 Go `log` 형식(날짜, 시각, 메시지)으로 다음 상황을 기록합니다.

- 요청 제한을 초과한 요청을 거부함(초과한 제한을 함께 기록)
- 제출 본문의 `method`나 필드 때문에 요청을 거부함([제출 본문 거부](#제출-본문-거부))
- 설정 변경 요청의 세션을 조회하는 중 Kratos 공개 API에 연결할 수 없음
- 계정 복구로 생성된 세션이 아닌 세션의 설정 변경 요청을 거부함
- 이미 사용된 Turnstile 토큰을 거부함
- Turnstile 검증을 수행할 수 없음(메서드와 경로를 함께 기록)
- 메일 제출 훅 호출 실패
- 접근 기록 출력 실패
- 시작 실패(환경 변수 값이 잘못됨, 게스트 기능에 필요한 값이 없음, 포트를 열 수 없음)

### 제출 본문 거부

[제출 본문](submit-bodies.md)을 `method`나 필드 때문에 거부하면 다음 중 한 줄을 기록합니다.

| 상황 | 메시지 |
| --- | --- |
| `method`가 정의하지 않은 필드가 있음 | `POST /self-service/login 제출의 method "password"가 정의하지 않은 필드 "traits"가 있어 거절함` |
| 값의 형식이 정의와 다름 | `POST /self-service/login 제출의 method "password"에서 필드 "identifier"의 형식이 달라 거절함(받는 형식: 문자열)` |
| `method`가 그 경로에 정의된 값이 아님 | `POST /self-service/login 제출의 method가 그 경로에 정의된 값이 아니어서 거절함` |

경로는 `/identity` 접두사와 쿼리 문자열을 뺀 [제출 경로](../flow/checks.md)입니다. 필드 이름은 응답의 `reason`에 들어가는 이름과 같습니다. 따옴표로 감싸 64바이트까지만 기록하고, 필드의 값은 기록하지 않습니다. JSON이나 폼으로 해석할 수 없는 본문과 키가 중복된 본문은 거부하되 기록하지 않습니다.
