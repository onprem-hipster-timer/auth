# 로그

모든 컨테이너는 로그를 표준 출력과 표준 오류에 한 줄씩 출력합니다. 요청마다 Envoy가 접근 로그를 남기고, 로그인과 회원 가입은 Kratos가 자신의 로그에 남깁니다. 두 로그는 요청 id로 연결됩니다.

| 내용 | 남기는 곳 | 형식 |
| --- | --- | --- |
| 요청의 시각, 경로, 상태, 클라이언트 주소 | Envoy | JSON |
| 로그인, 회원 가입의 계정과 세션 | Kratos | JSON |
| 클라이언트 승인과 철회의 계정과 클라이언트 주소 | 인가 서비스 | JSON |
| policy 서비스가 거부한 까닭과 외부 호출 실패 | policy 서비스 | Go `log` 형식 |
| 훅 클라이언트 등록과 훅 요청 토큰을 받지 못한 까닭 | `hook-client` | Go `log` 형식 |

## 접근 로그

Envoy는 모든 리스너의 요청마다 표준 출력에 JSON 한 줄을 남깁니다. `/health/alive` 요청은 남기지 않습니다.

```json
{"client":"203.0.113.70","duration_ms":183,"listener":"ingress","method":"POST","path":"/identity/self-service/login","request_id":"18d244d2-0e4c-495d-b208-fe43e180b0f6","response_flags":"-","status":200,"time":"2026-12-01T02:11:35.556Z","upstream_cluster":"kratos"}
```

{% include-markdown "../_generated/access-log.md" %}

`client`는 [클라이언트 주소](../features/proxy.md#클라이언트-주소)입니다.

`/health/ready` 요청의 `upstream_cluster`는 Envoy가 직접 답했을 때도 `hydra`입니다. 원인은 `response_flags`로 구분합니다([상태 확인 실패 원인](../flow/request.md#상태-확인-실패-원인)).

경로에 퍼센트 인코딩된 슬래시나 역슬래시가 있어 400으로 응답한 요청은 `path`와 `request_id`가 `null`이고, `client`는 Envoy에 연결한 쪽 주소입니다([경로 구분](../flow/request.md#경로-구분)).

## 로그인과 회원 가입

Kratos는 로그인과 회원 가입이 성공하면 JSON 한 줄을 남깁니다(`deploy/kratos/kratos.yml`의 `log.level: info`, `log.format: json`).

| 상황 | `msg` | 계정과 세션 |
| --- | --- | --- |
| 로그인(API 플로우) | `Identity authenticated successfully and was issued an Ory Kratos Session Token.` | `identity_id`, `session_id` |
| 로그인(브라우저 플로우, `login_challenge`로 시작한 로그인 포함) | `Identity authenticated successfully and was issued an Ory Kratos Session Cookie.` | `identity_id`, `session_id` |
| 회원 가입 | `A new identity has registered using self-service registration.` | `identity_id` |
| 로그인 실패 | `Encountered self-service login error.` | 없음. 플로우 id(`login_flow.id`)와 오류 메시지만 남습니다 |

각 줄의 `http_request.headers`에 있는 `x-request-id`는 그 요청의 접근 로그 `request_id`와 같은 값입니다. Envoy가 요청마다 새로 만들며, 클라이언트가 보낸 값은 사용하지 않습니다. 이 값으로 로그인 한 건의 계정(`identity_id`)과 클라이언트 주소(`client`)를 연결합니다.

Kratos 관리 API의 세션 조회(`devices`)에도 세션마다의 접속 주소와 User-Agent가 있습니다. 이 주소는 Kratos가 요청 헤더에서 직접 읽은 값이라 접근 로그의 `client`와 다를 수 있으며([Kratos 세션의 기기 주소](../flow/request.md#kratos와-hydra-전달-헤더)), 세션을 삭제하면 함께 삭제됩니다.

!!! warning "Kratos 로그에 남는 값"
    Kratos는 info 수준에서 Hydra 관리 API를 호출한 주소와 로그인 응답의 이동 주소를 로그에 남기며, 여기에 `login_challenge`와 `login_verifier`가 들어 있습니다. 두 값은 한 번만 사용할 수 있고 로그인 요청의 유효 시간이 지나면 만료됩니다. 로그를 읽을 수 있는 대상을 제한하고 보관 기간을 정하세요.

    요청의 쿼리 문자열, `Authorization`, `Cookie`, `X-Session-Token`은 Kratos가 가려서 남깁니다.

`kratos.yml`이나 `kratos.env`에서 로그 수준을 `warn` 이상으로 바꾸면 위 표의 줄이 남지 않습니다.

## 계정 접근 기록

인가 서비스는 클라이언트 승인을 수락하거나 사용자가 승인을 철회하면 표준 출력에 JSON 한 줄을 남깁니다. 줄 앞에 날짜나 접두사가 없어 로그 수집기가 그대로 JSON으로 읽습니다.

```json
{"audit":"account_access","event":"client_approved","identity_id":"8f0c3a52-4b1e-4d8a-9c55-2f6b1d0e7a31","ip":"203.0.113.70","at":"2026-12-01T02:11:35Z","client_id":"partner-app","scope":["openid","offline_access"]}
{"audit":"account_access","event":"client_revoked","identity_id":"8f0c3a52-4b1e-4d8a-9c55-2f6b1d0e7a31","ip":"203.0.113.70","at":"2026-12-02T08:40:12Z","client_id":"partner-app"}
```

| 필드 | 값 |
| --- | --- |
| `audit` | 항상 `account_access` |
| `event` | `client_approved`(승인 수락) 또는 `client_revoked`(승인 철회) |
| `identity_id` | 계정의 identity id |
| `ip` | [클라이언트 주소](../features/proxy.md#클라이언트-주소). 접근 로그의 `client`와 같은 값이며, 요청이 Envoy를 거치지 않았으면 `null`입니다 |
| `at` | 기록한 시각(UTC, RFC 3339) |
| `client_id` | 클라이언트의 `client_id` |
| `scope` | 준 scope. `client_approved`에만 있습니다 |

`client_approved`는 사용자가 인가 화면에서 승인했을 때와 [화면 없는 수락](../features/consent.md#화면-없는-수락) 모두에 남습니다. 거부, 토큰 갱신, 승인 목록 조회에는 남지 않습니다.

URL client_id 클라이언트의 `scope`에는 사용자가 쓰기 권한을 켜고 승인했을 때만 쓰기 scope가 들어갑니다. 선택 scope도 사용자가 켠 것만 들어갑니다.

`client_revoked`는 `DELETE /consent/approvals`의 철회를 Hydra가 마친 뒤에 남습니다([철회](../features/consent.md#철회)).

이메일과 이름은 남기지 않습니다.

이 줄의 보관과 삭제는 운영자가 정하고 수행합니다.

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

## hook-client의 로그

표준 오류에 Go `log` 형식으로 다음 줄을 기록합니다. 토큰을 받을 때마다 남기는 줄은 없습니다.

| 상황 | 메시지 |
| --- | --- |
| 프로세스의 첫 토큰 요청에서 훅 클라이언트를 Hydra에 등록함 | `훅 클라이언트 <client_id>를 Hydra에 등록함` |
| 토큰을 받지 못해 훅 요청에 401을 응답함 | `훅 요청 토큰을 받지 못해 401로 응답함: <원인>` |
| `KRATOS_HOOK_URL`을 설정하지 않아 연결을 받지 않음 | `훅 클라이언트 파일이 비어 있어(KRATOS_HOOK_URL 미설정) hook-client를 실행하지 않음` |

`<원인>`에는 실패한 단계(등록, 토큰 요청)와 Hydra의 응답 상태나 연결 오류가 들어갑니다. 응답별로 원인을 찾는 순서는 [hook-client](../contribute/hook-client.md#응답별-원인)에 있습니다.
