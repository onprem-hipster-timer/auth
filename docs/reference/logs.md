# 로그

모든 컨테이너는 로그를 표준 출력과 표준 오류에 한 줄씩 출력합니다. 요청마다 Envoy가 접근 로그를 남기고, 로그인과 회원 가입은 Kratos가 자신의 로그에 남깁니다. 두 로그는 요청 id로 연결됩니다.

| 내용 | 남기는 곳 | 형식 |
| --- | --- | --- |
| 요청의 시각, 경로, 상태, 클라이언트 주소 | Envoy | JSON |
| 로그인, 회원 가입의 계정과 세션 | Kratos | JSON |
| policy 서비스가 거부한 까닭과 외부 호출 실패 | policy 서비스 | Go `log` 형식 |

## 접근 로그

Envoy는 공개 리스너와 관리 리스너의 요청마다 표준 출력에 JSON 한 줄을 남깁니다. `/healthz` 요청은 남기지 않습니다.

```json
{"client":"203.0.113.70","duration_ms":183,"listener":"ingress","method":"POST","path":"/identity/self-service/login","request_id":"18d244d2-0e4c-495d-b208-fe43e180b0f6","response_flags":"-","status":200,"time":"2026-12-01T02:11:35.556Z","upstream_cluster":"kratos"}
```

{% include-markdown "../_generated/access-log.md" %}

`client`는 [클라이언트 주소](../features/proxy.md#클라이언트-주소)입니다.

## 로그인과 회원 가입

Kratos는 로그인과 회원 가입이 성공하면 JSON 한 줄을 남깁니다(`deploy/kratos/kratos.yml`의 `log.level: info`, `log.format: json`).

| 상황 | `msg` | 계정과 세션 |
| --- | --- | --- |
| 로그인(API 플로우) | `Identity authenticated successfully and was issued an Ory Kratos Session Token.` | `identity_id`, `session_id` |
| 로그인(브라우저 플로우, `login_challenge`로 시작한 로그인 포함) | `Identity authenticated successfully and was issued an Ory Kratos Session Cookie.` | `identity_id`, `session_id` |
| 회원 가입 | `A new identity has registered using self-service registration.` | `identity_id` |
| 로그인 실패 | `Encountered self-service login error.` | 없음. 플로우 id(`login_flow.id`)와 오류 메시지만 남습니다 |

각 줄의 `http_request.headers`에 있는 `x-request-id`는 그 요청의 접근 로그 `request_id`와 같은 값입니다. Envoy가 요청마다 새로 만들며, 클라이언트가 보낸 값은 사용하지 않습니다. 이 값으로 로그인 한 건의 계정(`identity_id`)과 클라이언트 주소(`client`)를 연결합니다.

Kratos 관리 API의 세션 조회(`devices`)에도 세션마다의 접속 주소와 User-Agent가 있습니다. 이 주소는 Kratos가 요청 헤더에서 직접 읽은 값이라 접근 로그의 `client`와 다를 수 있으며([Kratos 세션의 기기 주소](../flow/request.md#kratos와-hydra로-전달하는-헤더)), 세션을 삭제하면 함께 삭제됩니다.

!!! warning "Kratos 로그에 남는 값"
    Kratos는 info 수준에서 Hydra 관리 API를 호출한 주소와 로그인 응답의 이동 주소를 로그에 남기며, 여기에 `login_challenge`와 `login_verifier`가 들어 있습니다. 두 값은 한 번만 사용할 수 있고 로그인 요청의 유효 시간이 지나면 만료됩니다. 로그를 읽을 수 있는 대상을 제한하고 보관 기간을 정하세요.

    요청의 쿼리 문자열, `Authorization`, `Cookie`, `X-Session-Token`은 Kratos가 가려서 남깁니다.

`kratos.yml`이나 `kratos.env`에서 로그 수준을 `warn` 이상으로 바꾸면 위 표의 줄이 남지 않습니다.

## policy 서비스의 로그

표준 오류에 Go `log` 형식(날짜, 시각, 메시지)으로 다음 상황을 기록합니다.

- 제출 본문의 `method`나 필드 때문에 요청을 거부함([제출 본문 거부](#제출-본문-거부))
- 설정 변경 요청의 세션을 조회하는 중 Kratos 공개 API에 연결할 수 없음
- 계정 복구로 생성된 세션이 아닌 세션의 설정 변경 요청을 거부함
- 이미 사용된 Turnstile 토큰을 거부함
- Turnstile 검증을 수행할 수 없음(메서드와 경로를 함께 기록)
- 메일 제출 훅 호출 실패
- 시작 실패(환경 변수 값이 잘못됨, 게스트 기능에 필요한 값이 없음, 포트를 열 수 없음)

요청 제한을 초과한 요청은 접근 로그에 `status` 429, `response_flags` `RL`로 남습니다.

### 제출 본문 거부

[제출 본문](submit-bodies.md)을 `method`나 필드 때문에 거부하면 다음 중 한 줄을 기록합니다.

| 상황 | 메시지 |
| --- | --- |
| `method`가 정의하지 않은 필드가 있음 | `POST /self-service/login 제출의 method "password"가 정의하지 않은 필드 "traits"가 있어 거절함` |
| 값의 형식이 정의와 다름 | `POST /self-service/login 제출의 method "password"에서 필드 "identifier"의 형식이 달라 거절함(받는 형식: 문자열)` |
| `method`가 그 경로에 정의된 값이 아님 | `POST /self-service/login 제출의 method가 그 경로에 정의된 값이 아니어서 거절함` |

경로는 `/identity` 접두사와 쿼리 문자열을 뺀 [제출 경로](../flow/checks.md)입니다. 필드 이름은 응답의 `reason`에 들어가는 이름과 같습니다. 따옴표로 감싸 64바이트까지만 기록하고, 필드의 값은 기록하지 않습니다. JSON이나 폼으로 해석할 수 없는 본문과 키가 중복된 본문은 거부하되 기록하지 않습니다.
