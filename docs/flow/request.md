# 요청 경로

auth는 프로세스 다섯 개로 구성됩니다. 다섯 프로세스는 네트워크 네임스페이스 하나를 공유하고 루프백 주소로 통신합니다. 주소와 포트는 코드에 고정되어 있어 변경할 수 없습니다.

## 컨테이너

| 컨테이너 | 이미지 | 역할 |
| --- | --- | --- |
| Envoy | 공식 이미지 `envoyproxy/envoy` | 모든 요청을 받아 Kratos, Hydra, 승인 서비스로 전달합니다. Kratos로 가는 요청 중 검사가 필요한 요청은 policy 서비스의 검사를 거칩니다 |
| policy 서비스 | 이 저장소의 `cmd/policy`를 ko로 빌드한 이미지 | Envoy의 ext_proc 호출을 받아 Kratos로 가는 요청을 검사합니다 |
| 승인 서비스 | policy 서비스와 같은 이미지(`consent` 명령) | Hydra의 승인 요청을 처리합니다([클라이언트 승인](../features/consent.md)) |
| Kratos | `oryd/kratos` | 회원 가입, 로그인, 이메일 인증, 계정 복구, 설정 변경, 세션을 처리합니다 |
| Hydra | `oryd/hydra` | OAuth 2.0과 OpenID Connect를 처리합니다 |

이미지 버전은 [Compose 서비스](../reference/containers.md#compose-서비스)에서 확인할 수 있습니다.

```mermaid
flowchart TB
    client(["클라이언트"])
    subgraph instance["네트워크 네임스페이스"]
        envoy["<b>Envoy</b><br/>요청 수신과 전달"]
        subgraph own["auth의 서비스"]
            direction LR
            policy["<b>policy 서비스</b><br/>Kratos 요청 검사"]
            consent["<b>승인 서비스</b><br/>승인 처리"]
        end
        subgraph ory["Ory"]
            direction LR
            kratos["<b>Kratos</b><br/>공개 API · 관리 API"]
            hydra["<b>Hydra</b><br/>공개 API · 관리 API"]
        end
    end
    subgraph external["외부 서비스"]
        direction LR
        turnstile{{"<b>Turnstile</b><br/>siteverify · 선택"}}
        hook{{"<b>메일 제출 훅</b><br/>메일 발송 알림 · 선택"}}
    end

    client --> envoy
    envoy <-->|"ext_proc gRPC"| policy
    envoy -->|"/consent"| consent
    envoy -->|"/identity/ 하위 경로"| kratos
    envoy -->|"나머지 경로"| hydra
    policy -->|"세션 조회"| kratos
    consent -->|"세션 조회, 계정 조회"| kratos
    consent -->|"승인 요청 조회, 수락, 거부"| hydra
    kratos -->|"로그인 요청 수락"| hydra
    hydra -->|"토큰 갱신 훅"| consent
    policy -.-> turnstile
    policy -.-> hook

    classDef proxy fill:transparent,stroke:#AC6199,stroke-width:2px
    classDef go fill:transparent,stroke:#00ADD8,stroke-width:2px
    classDef ory fill:transparent,stroke:#5528FF,stroke-width:2px
    classDef infra fill:transparent,stroke:#607D8B,stroke-width:2px
    classDef opt fill:transparent,stroke:#F38020,stroke-width:2px,stroke-dasharray:5 4
    class envoy proxy
    class policy,consent go
    class kratos,hydra ory
    class turnstile,hook opt
    style instance fill:transparent,stroke:#2496ED,stroke-width:2px,stroke-dasharray:6 4
    style own fill:transparent,stroke:#00ADD8,stroke-width:1px,stroke-dasharray:3 3
    style ory fill:transparent,stroke:#5528FF,stroke-width:1px,stroke-dasharray:3 3
    style external fill:transparent,stroke:#B0BEC5,stroke-width:1px,stroke-dasharray:3 3
```

요청은 위에서 아래로 전달됩니다. Envoy가 모든 요청을 받고, auth의 두 서비스가 그 요청을 검사하거나 처리하며, 계정과 토큰은 Kratos와 Hydra가 관리합니다. Kratos, Hydra, 승인 서비스가 서로 주고받는 호출은 [Kratos와 Hydra](kratos-hydra.md)에 있습니다.

점선은 게스트 기능을 활성화했거나 `MAIL_SUBMIT_HOOK_URL`을 설정했을 때만 발생하는 호출입니다. 자세한 내용은 [외부 호출](../reference/outbound.md)을 참고하세요.

## 경로 구분

Envoy는 경로를 정규화한 다음 `/identity/`로 시작하는지 확인합니다. 대소문자를 구분합니다. `/identity/`로 시작하면 접두사를 제거한 경로를 Kratos로 전달합니다. `/consent`와 `/consent/`로 시작하는 경로는 승인 서비스로, 그 밖의 경로는 Hydra로 경로를 그대로 전달합니다.

{% include-markdown "../_generated/paths.md" %}

!!! warning "접두사와 일치하지 않는 경로"
    접두사는 끝의 슬래시까지 포함한 `/identity/`입니다. 표의 `/identity`처럼 슬래시가 없는 경로나 `/Identity/x`처럼 대소문자가 다른 경로는 접두사와 일치하지 않으므로 Hydra로 전달되고, Hydra에는 해당 경로가 없어 404가 반환됩니다. Kratos를 호출하는 클라이언트는 반드시 `/identity/`로 시작하는 주소를 사용해야 합니다.

정규화 과정에서 `..`과 `.`이 해석됩니다. `/a/../identity/x`는 Kratos의 `/x`로, `/identity/../oauth2/token`은 Hydra의 `/oauth2/token`으로 전달됩니다. `/identity%2Fx`처럼 슬래시가 퍼센트 인코딩된 경로는 Hydra로 전달됩니다.

## 요청 처리 흐름

Envoy는 Kratos로 가는 요청 중 메서드가 POST, PUT, PATCH, DELETE이거나 경로가 [셀프서비스 제출 경로](checks.md)인 요청만 전달하기 전에 policy 서비스를 호출합니다. 세션 조회(`/sessions/whoami`)나 플로우 생성·조회 같은 나머지 Kratos 요청과 Hydra, 승인 서비스로 가는 요청은 policy 서비스를 거치지 않습니다. Kratos 셀프서비스 플로우의 제출 요청은 다음과 같이 처리됩니다.

```mermaid
sequenceDiagram
    participant C as 클라이언트
    participant E as Envoy
    participant P as policy 서비스
    participant K as Kratos
    C->>E: POST /identity/self-service/login?flow=...
    E->>E: 경로 정규화, 본문 수신(크기 제한 적용)
    E->>E: 클라이언트 주소별 요청 제한
    E->>P: 요청 헤더
    P-->>E: 본문 요청
    E->>P: 요청 본문
    P->>P: 검사 단계를 순서대로 실행
    alt 검사에서 거부
        P-->>E: 즉시 응답
        E-->>C: JSON 오류 응답
    else 모든 검사 통과
        P-->>E: 수정한 본문, 식별자별 요청 제한의 키
        E->>E: 식별자별 요청 제한
        E->>K: 접두사를 제거한 경로, Host는 Kratos 주소
        K-->>E: 응답
        E->>P: 응답 헤더(메일 발송 요청만)
        P-->>E: 변경 없음
        E-->>C: 응답
    end
```

policy 서비스는 셀프서비스 제출 경로로 들어온 GET 이외의 요청만 본문까지 받아 검사하고, 나머지 요청은 헤더만으로 검사합니다. 검사 단계와 순서는 [검사 순서](checks.md)를 참고하세요.

[요청 제한](../features/rate-limits.md)은 Envoy가 적용합니다. 클라이언트 주소별 제한을 초과한 요청은 policy 서비스를 호출하지 않고 429로 응답하며, 식별자별 제한은 policy 서비스의 검사를 모두 통과한 요청에만 적용됩니다. Kratos의 응답 본문은 policy 서비스로 보내지 않습니다.

### Kratos와 Hydra로 전달하는 헤더

Envoy는 공개 리스너로 받은 요청의 헤더를 다음과 같이 처리하고, 그 외의 헤더는 그대로 전달합니다.

| 요청 헤더 | Envoy의 처리 |
| --- | --- |
| `X-Forwarded-For` | 받은 값 끝에 Envoy에 연결한 쪽의 주소를 덧붙입니다 |
| `X-Forwarded-Proto` | `TRUSTED_PROXY_HOPS`가 0이면 `http`로 설정하고, 1 이상이면 받은 값을 전달합니다 |
| `X-Request-Id` | 새 값으로 바꿉니다. [접근 로그](../reference/logs.md#접근-로그)의 `request_id`와 같은 값입니다 |
| `x-envoy-`로 시작하는 헤더 | 클라이언트가 보낸 것은 제거합니다. `X-Envoy-External-Address`에는 Envoy가 정한 [클라이언트 주소](../features/proxy.md#클라이언트-주소)를 넣습니다 |

{% include-markdown "../_generated/headers.md" %}

!!! note "Kratos 세션의 기기 주소"
    Kratos는 세션의 기기 정보(`devices[].ip_address`)를 `True-Client-IP`, `Cf-Connecting-IP`, `X-Real-IP`, `X-Forwarded-For` 순서로 읽어 기록합니다. Envoy는 이 헤더들을 그대로 전달하므로, 앞단 프록시가 걸러 내지 않으면 클라이언트가 보낸 값이 기록될 수 있습니다. 클라이언트 주소는 접근 로그의 `client`를 기준으로 확인하세요.

### Kratos 응답

Envoy는 Kratos 응답을 `Set-Cookie`를 포함해 그대로 반환합니다. 리다이렉트 응답은 따라가지 않고 `Location` 헤더와 함께 반환합니다. 세션은 브라우저 플로우에서는 쿠키(`ory_kratos_session`)로, API 플로우에서는 `X-Session-Token` 헤더로 전달됩니다.

### Hydra 요청

Hydra로 가는 요청은 policy 서비스를 거치지 않습니다. 본문은 Kratos 요청과 같은 크기 제한까지 받은 뒤 전달하며, 넘는 요청에는 413으로 응답합니다([본문 크기 제한](../reference/limits.md#envoy의-시간과-본문-크기-제한)). 헤더는 위의 첫 번째 표와 같이 처리합니다.

### policy 서비스 장애

!!! danger "policy 서비스 중단 시 검사 대상 요청 실패"
    Envoy는 policy 서비스에 연결할 수 없으면 policy 서비스가 검사하는 Kratos 요청을 전달하지 않고 500으로 응답합니다. 로그인, 회원 가입, 이메일 인증, 계정 복구, 설정 변경을 할 수 없습니다. 나머지 Kratos 요청과 Hydra, 승인 서비스로 가는 요청은 그대로 전달합니다. `/healthz`는 503으로 응답합니다.

## 상태 확인

`/healthz`는 Envoy가 직접 응답합니다. Envoy, policy 서비스, 승인 서비스, Kratos, Hydra가 모두 정상이면 200, 하나라도 비정상이면 503입니다. policy 서비스의 검사와 요청 제한, 앞단 프록시 확인은 적용되지 않습니다.

Envoy는 네 서비스의 상태를 다음과 같이 주기적으로 확인합니다.

{% include-markdown "../_generated/health.md" %}

Kratos와 Hydra 각각의 상태는 `/identity/health/ready`(Kratos)와 `/health/ready`(Hydra)로 확인할 수 있습니다.
