# 구성과 요청 경로

auth는 컨테이너 네 개로 이루어집니다. 네 컨테이너는 한 인스턴스에서 같은 네트워크 네임스페이스를 쓰고, localhost로 서로를 부릅니다. 모든 주소와 포트는 코드에 고정돼 있습니다.

## 컨테이너

| 컨테이너 | 이미지 | 하는 일 |
| --- | --- | --- |
| Envoy | 공식 이미지 `envoyproxy/envoy` | 모든 요청을 받아 policy 서비스에 묻고 Kratos나 Hydra로 넘깁니다 |
| policy 서비스 | 이 저장소의 `cmd/policy`를 ko로 만든 이미지 | Envoy의 ext_proc 요청을 받아 Kratos로 가는 요청을 검사합니다 |
| Kratos | `oryd/kratos` | 가입, 로그인, 인증, 복구, 설정, 세션을 맡습니다 |
| Hydra | `oryd/hydra` | OAuth 2.0과 OpenID Connect를 맡습니다 |

이 저장소가 확인하는 이미지 버전은 `integration/compose.yaml`의 `image:` 줄에 있습니다. 파일 전체는 [네 프로세스 띄우기](running.md#compose-파일)에 실려 있습니다.

```mermaid
flowchart LR
    client[클라이언트] --> envoy
    subgraph instance[인스턴스: localhost를 함께 씀]
        envoy[Envoy] -- "ext_proc gRPC" --> policy[policy 서비스]
        envoy -- "/identity/ 아래" --> kratos[Kratos 공개 API]
        envoy -- "그 밖의 경로" --> hydra[Hydra 공개 API]
        policy -- "whoami" --> kratos
    end
    policy -.-> turnstile[Turnstile siteverify]
    policy -.-> run[메타데이터 서버, Cloud Run API]
```

점선은 게스트 규칙을 켰을 때와 `KRATOS_COURIER_JOB`을 정했을 때만 나가는 요청입니다. 자세한 내용은 [로그와 바깥 호출](logs-and-outbound.md)에 있습니다.

## 포트

{% include-markdown "../_generated/ports.md" %}

Envoy만 인스턴스 바깥에서 받습니다. Envoy는 Kratos와 Hydra의 관리 API로 넘기는 경로가 없습니다([관리 API](running.md#관리-api)). Envoy 관리 인터페이스는 켜지 않습니다.

## TLS와 전달 헤더

Envoy는 평문 HTTP로 받습니다. Envoy 설정에는 TLS가 없으므로, TLS는 Envoy 앞에서 끝냅니다.

| 헤더 | Kratos로 가는 요청 | Hydra로 가는 요청 |
| --- | --- | --- |
| `X-Forwarded-Proto` | 클라이언트가 보낸 값을 그대로 넘깁니다. 없으면 Envoy가 `http`를 붙입니다 | Kratos 쪽과 같습니다 |
| `X-Forwarded-For` | policy 서비스가 맨 왼쪽 값을 [클라이언트 IP](#클라이언트-ip)로 쓰고, Kratos로는 넘기지 않습니다 | 보낸 값 그대로 넘깁니다. Envoy가 값을 덧붙이지 않습니다 |

Envoy 앞의 프록시가 `X-Forwarded-For`와 `X-Forwarded-Proto`를 붙이면 그 값이 위처럼 쓰입니다.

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

policy 서비스는 아래 헤더만 Kratos로 넘기고 나머지(`Cookie`, `X-Forwarded-For` 포함)는 지웁니다.

{% include-markdown "../_generated/headers.md" %}

클라이언트가 `X-Forwarded-Proto`를 보내지 않으면 Envoy가 `X-Forwarded-Proto: http`를 붙입니다. Envoy는 Host를 Kratos 주소로 바꿉니다.

### Kratos 응답

Envoy는 Kratos 응답의 `Set-Cookie`를 지우고 내보냅니다. 리다이렉트는 따라가지 않고 `Location`과 함께 그대로 돌려줍니다. 쿠키가 오가지 않으므로 클라이언트는 API 플로우(`/identity/self-service/<플로우>/api`)를 만들고 세션 토큰을 `X-Session-Token`에 담아 보냅니다.

### Hydra로 가는 요청

Hydra로 가는 요청은 헤더를 지우지 않고, 본문을 모으지 않고 흘려 넘깁니다. Kratos 쪽 본문 상한도 적용하지 않습니다.

### policy 서비스에 닿지 않을 때

Envoy는 요청을 넘기지 않고 500으로 답합니다. 경로와 상관없이 같습니다.

### 클라이언트 IP

요청 한도와 접근 기록의 클라이언트 IP는 `X-Forwarded-For`의 맨 왼쪽 값입니다. `X-Forwarded-For`가 없거나 맨 왼쪽 값이 비었으면 Envoy에 연결한 주소입니다.
