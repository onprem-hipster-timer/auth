# 구성과 요청 경로

auth는 프로세스 네 개로 이루어집니다. 네 프로세스는 한 네트워크 네임스페이스를 함께 쓰고 루프백 주소로 서로를 부릅니다. 모든 주소와 포트는 코드에 고정돼 있습니다.

## 컨테이너

| 컨테이너 | 이미지 | 하는 일 |
| --- | --- | --- |
| Envoy | 공식 이미지 `envoyproxy/envoy` | 모든 요청을 받아 policy 서비스에 묻고 Kratos나 Hydra로 넘깁니다 |
| policy 서비스 | 이 저장소의 `cmd/policy`를 ko로 만든 이미지 | Envoy의 ext_proc 요청을 받아 Kratos로 가는 요청을 검사합니다 |
| Kratos | `oryd/kratos` | 가입, 로그인, 인증, 복구, 설정, 세션을 맡습니다 |
| Hydra | `oryd/hydra` | OAuth 2.0과 OpenID Connect를 맡습니다 |

고정한 이미지 버전은 [템플릿의 컨테이너](running.md#템플릿의-컨테이너)에 있습니다.

```mermaid
flowchart LR
    client[클라이언트] --> envoy
    subgraph instance[한 네트워크 네임스페이스]
        envoy[Envoy] -- "ext_proc gRPC" --> policy[policy 서비스]
        envoy -- "/identity/ 아래" --> kratos[Kratos 공개 API]
        envoy -- "그 밖의 경로" --> hydra[Hydra 공개 API]
        policy -- "whoami" --> kratos
    end
    policy -.-> turnstile[Turnstile siteverify]
    policy -.-> hook[메일 제출 훅 URL]
```

점선은 게스트 규칙을 켰을 때와 `MAIL_SUBMIT_HOOK_URL`을 정했을 때만 나가는 요청입니다. 자세한 내용은 [로그와 바깥 호출](logs-and-outbound.md)에 있습니다.

## 포트

{% include-markdown "../_generated/ports.md" %}

Envoy만 네트워크 네임스페이스 바깥에서 받습니다. Envoy는 Kratos와 Hydra의 관리 API로 넘기는 경로가 없습니다([템플릿의 컨테이너](running.md#템플릿의-컨테이너)). Envoy 관리 인터페이스는 켜지 않습니다.

## 앞단 프록시가 줄 것

Envoy는 평문 HTTP로 받고 TLS 설정이 없습니다. TLS는 Envoy 앞에서 끝냅니다.

| 헤더 | 쓰이는 곳 |
| --- | --- |
| `X-Forwarded-Proto` | Kratos와 Hydra로 그대로 넘깁니다. 없으면 Envoy가 `http`를 붙입니다 |
| `CLIENT_IP_HEADER`로 정한 헤더 | policy 서비스가 요청 한도와 접근 기록의 클라이언트 주소로 씁니다. 값에 쉼표가 있으면 마지막 항목을 씁니다 |

`CLIENT_IP_HEADER`를 비워 두면 policy 서비스는 어떤 요청 헤더도 믿지 않고 Envoy에 연결한 쪽 주소를 씁니다. 정했는데 요청에 그 헤더가 없거나 마지막 항목이 비어도 연결한 쪽 주소를 씁니다.

!!! warning "앞단 프록시를 거치면 클라이언트 주소 헤더를 정합니다"
    `CLIENT_IP_HEADER`를 비워 두면 앞단 프록시를 거친 요청은 모두 프록시의 주소 하나로 세어, 요청 한도를 함께 씁니다. 앞단 프록시가 클라이언트 주소를 담아 보내는 헤더의 이름을 `CLIENT_IP_HEADER`에 넣습니다. 프록시가 그 헤더를 덮어쓰거나 값 끝에 덧붙이면, 클라이언트가 같은 헤더를 보내도 프록시가 넣은 값이 쓰입니다.

## 경로 나누기

Envoy는 경로를 정규화한 뒤 `/identity/`로 시작하는지 대소문자까지 같게 봅니다. 시작하면 접두사를 떼고(앞의 `/`는 남깁니다) Kratos로, 아니면 경로 그대로 Hydra로 넘깁니다. 쿼리 문자열은 그대로 따라갑니다.

{% include-markdown "../_generated/paths.md" %}

정규화는 `..`과 `.`을 풉니다. `/a/../identity/x`는 Kratos의 `/x`로, `/identity/../oauth2/token`은 Hydra의 `/oauth2/token`으로 갑니다. `/identity%2Fx`처럼 슬래시를 퍼센트 인코딩한 경로는 Hydra로 갑니다.

상태 확인은 두 서버의 `/health/ready`를 Envoy로 부릅니다. `/identity/health/ready`는 Kratos가, `/health/ready`는 Hydra가 답합니다.

## 요청 하나가 지나는 길

Envoy는 모든 요청을 넘기기 전에 policy 서비스에 묻습니다. policy 서비스는 Hydra로 가는 요청은 보지 않고 그대로 넘기게 합니다. Kratos로 가는 셀프서비스 제출은 다음 길을 지납니다.

```mermaid
sequenceDiagram
    participant C as 클라이언트
    participant E as Envoy
    participant P as policy 서비스
    participant K as Kratos
    C->>E: POST /identity/self-service/login?flow=...
    E->>E: 경로 정규화, 본문을 상한까지 다 받음
    E->>P: 요청 헤더
    P-->>E: 본문도 보낼 것
    E->>P: 요청 본문
    P->>P: 검사 단계를 순서대로 봄
    alt 걸린 단계가 있음
        P-->>E: 바로 보낼 응답
        E-->>C: JSON 거절 응답
    else 모든 단계를 지남
        P-->>E: 지울 헤더, 바꾼 본문
        E->>K: 접두사를 뗀 경로, Host는 Kratos 주소
        K-->>E: 응답
        E->>P: 응답 헤더와 본문(메일 제출, 로그인·가입만)
        P-->>E: 바꾸지 않음
        E-->>C: Set-Cookie를 뺀 응답
    end
```

policy 서비스는 셀프서비스 제출 경로로 가는 GET 밖의 요청만 본문까지 받아 검사하고, 나머지 요청은 요청 헤더만으로 검사합니다. 본문 없이 온 제출은 빈 본문으로 봅니다. 검사 단계와 순서는 [상한과 응답](limits.md#검사-순서)에 있습니다.

### Kratos로 가는 요청의 헤더

policy 서비스는 아래 헤더만 Kratos로 넘기고 나머지(`Cookie`, `X-Forwarded-For` 포함)는 지웁니다. `CLIENT_IP_HEADER`로 정한 헤더도 `KRATOS_FORWARD_HEADERS`에 두지 않으면 지웁니다.

{% include-markdown "../_generated/headers.md" %}

Envoy는 Host를 Kratos 주소로 바꿉니다.

Kratos는 세션의 기기 기록(`devices[].ip_address`)에 `X-Forwarded-For`, `True-Client-IP`, `X-Real-IP` 가운데 받은 헤더의 주소를 남기고, 받지 못하면 Envoy의 주소(`127.0.0.1:<포트>`)를 남깁니다. Kratos에 클라이언트 주소를 남기려면 앞단 프록시가 그 가운데 하나를 보내게 하고 그 이름을 `KRATOS_FORWARD_HEADERS`에 넣습니다.

### Kratos 응답

Envoy는 Kratos 응답의 `Set-Cookie`를 지우고 내보냅니다. 리다이렉트는 따라가지 않고 `Location`과 함께 그대로 돌려줍니다. 쿠키가 오가지 않으므로 클라이언트는 API 플로우(`/identity/self-service/<플로우>/api`)를 만들고 세션 토큰을 `X-Session-Token`에 담아 보냅니다.

### Hydra로 가는 요청

Hydra로 가는 요청은 헤더를 지우지 않고, 본문을 모으지 않고 흘려 넘깁니다. Kratos 쪽 본문 상한도 적용하지 않습니다.

### policy 서비스에 닿지 않을 때

!!! danger "policy 서비스가 멈추면 모든 요청이 멈춥니다"
    Envoy는 모든 요청을 넘기기 전에 policy 서비스에 묻고, 닿지 않으면 요청을 넘기지 않고 500으로 답합니다. Hydra로 가는 요청도 같습니다.
