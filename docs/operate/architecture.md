# 구성과 요청 경로

auth는 프로세스 네 개로 구성됩니다. 네 프로세스는 네트워크 네임스페이스 하나를 공유하고 루프백 주소로 통신합니다. 주소와 포트는 코드에 고정되어 있어 변경할 수 없습니다.

## 컨테이너

| 컨테이너 | 이미지 | 역할 |
| --- | --- | --- |
| Envoy | 공식 이미지 `envoyproxy/envoy` | 모든 요청을 받아 policy 서비스의 검사를 거친 뒤 Kratos나 Hydra로 전달합니다 |
| policy 서비스 | 이 저장소의 `cmd/policy`를 ko로 빌드한 이미지 | Envoy의 ext_proc 호출을 받아 Kratos로 가는 요청을 검사합니다 |
| Kratos | `oryd/kratos` | 회원 가입, 로그인, 이메일 인증, 계정 복구, 설정 변경, 세션을 처리합니다 |
| Hydra | `oryd/hydra` | OAuth 2.0과 OpenID Connect를 처리합니다 |

이미지 버전은 [컨테이너 구성](running.md#컨테이너-구성)에서 확인할 수 있습니다.

```mermaid
flowchart LR
    client[클라이언트] --> envoy
    subgraph instance[네트워크 네임스페이스]
        envoy[Envoy] -- "ext_proc gRPC" --> policy[policy 서비스]
        envoy -- "/identity/ 하위 경로" --> kratos[Kratos 공개 API]
        envoy -- "나머지 경로" --> hydra[Hydra 공개 API]
        policy -- "whoami" --> kratos
    end
    policy -.-> turnstile[Turnstile siteverify]
    policy -.-> hook[메일 제출 훅 URL]
```

점선은 게스트 기능을 활성화했거나 `MAIL_SUBMIT_HOOK_URL`을 설정했을 때만 발생하는 호출입니다. 자세한 내용은 [로그와 외부 호출](logs-and-outbound.md)을 참고하세요.

## 포트

{% include-markdown "../_generated/ports.md" %}

네임스페이스 외부에서 접근할 수 있는 것은 Envoy뿐입니다. Kratos와 Hydra의 관리 API는 [관리 API 접근](#관리-api-접근)에서 허용한 요청만 Envoy를 통해 접근할 수 있습니다.

## 상태 확인

`/healthz`는 Envoy가 직접 응답합니다. Envoy, policy 서비스, Kratos, Hydra가 모두 정상이면 200, 하나라도 비정상이면 503입니다. policy 서비스의 검사와 요청 제한, 앞단 프록시 확인은 적용되지 않습니다.

Envoy는 세 서비스의 상태를 다음과 같이 주기적으로 확인합니다.

{% include-markdown "../_generated/health.md" %}

Kratos와 Hydra 각각의 상태는 `/identity/health/ready`(Kratos)와 `/health/ready`(Hydra)로 확인할 수 있습니다.

## 앞단 프록시 요구 사항

Envoy는 평문 HTTP만 받습니다. TLS는 Envoy 앞단의 프록시에서 처리해야 합니다.

| 항목 | 설정 | 동작 |
| --- | --- | --- |
| 프로토콜 | 없음 | `X-Forwarded-Proto`는 Kratos와 Hydra로 그대로 전달됩니다. 없으면 Envoy가 `http`로 설정합니다 |
| 클라이언트 주소 | `CLIENT_IP_HEADER` | policy 서비스가 요청 제한과 접근 기록에 사용할 클라이언트 주소를 이 헤더에서 읽습니다. 값이 쉼표로 구분되어 있으면 마지막 항목을 사용합니다 |
| 앞단 프록시 확인 | `ORIGIN_HEADER_NAME`, `ORIGIN_HEADER_VALUE` | 앞단 프록시를 거치지 않은 요청을 거부할 때 사용합니다. 설정하면 이 헤더의 값이 일치하지 않는 요청에 Envoy가 403(본문 `RBAC: access denied`)으로 응답합니다. 헤더는 Kratos와 Hydra로 전달하기 전에 제거됩니다 |

!!! warning "앞단 프록시 사용 시 클라이언트 주소"
    `CLIENT_IP_HEADER`를 설정하지 않으면 앞단 프록시를 거친 요청이 모두 프록시 주소 하나로 집계되어, 전체 클라이언트가 요청 제한 하나를 나눠 쓰게 됩니다. 앞단 프록시가 클라이언트 주소를 담아 보내는 헤더의 이름을 `CLIENT_IP_HEADER`에 지정하세요. 프록시가 이 헤더를 덮어쓰거나 값 끝에 주소를 추가하도록 설정되어 있어야, 클라이언트가 같은 헤더를 보내더라도 프록시가 넣은 값이 사용됩니다.

## 교차 출처 요청(CORS)

웹 클라이언트가 다른 출처에서 요청한다면 `CORS_ALLOWED_ORIGINS`에 그 출처를 지정합니다. 설정하면 Envoy가 사전 요청(preflight)에 직접 응답하고, policy 서비스의 거부 응답과 Envoy의 오류 응답을 포함한 모든 응답에 CORS 헤더를 추가합니다. 쿠키는 허용하지 않습니다.

| 항목 | 값 |
| --- | --- |
| 허용 메서드 | `GET`, `POST`, `DELETE` |
| 허용 요청 헤더 | `Content-Type`, `Accept`, `Authorization`, `X-Session-Token`, `X-Turnstile-Token` |
| 공개 응답 헤더 | `Retry-After` |

!!! note "앞단 프록시 확인과의 순서"
    앞단 프록시 확인이 먼저 적용됩니다. 여기서 거부된 403 응답에는 CORS 헤더가 없습니다.

## 경로 구분

Envoy는 경로를 정규화한 다음 `/identity/`로 시작하는지 확인합니다. 대소문자를 구분합니다. `/identity/`로 시작하면 접두사를 제거한 경로를 Kratos로 전달하고, 그렇지 않으면 경로를 그대로 Hydra로 전달합니다.

{% include-markdown "../_generated/paths.md" %}

!!! warning "접두사와 일치하지 않는 경로"
    접두사는 끝의 슬래시까지 포함한 `/identity/`입니다. 표의 `/identity`처럼 슬래시가 없는 경로나 `/Identity/x`처럼 대소문자가 다른 경로는 접두사와 일치하지 않으므로 Hydra로 전달되고, Hydra에는 해당 경로가 없어 404가 반환됩니다. Kratos를 호출하는 클라이언트는 반드시 `/identity/`로 시작하는 주소를 사용해야 합니다.

정규화 과정에서 `..`과 `.`이 해석됩니다. `/a/../identity/x`는 Kratos의 `/x`로, `/identity/../oauth2/token`은 Hydra의 `/oauth2/token`으로 전달됩니다. `/identity%2Fx`처럼 슬래시가 퍼센트 인코딩된 경로는 Hydra로 전달됩니다.

## 요청 처리 흐름

Envoy는 모든 요청을 전달하기 전에 policy 서비스를 호출합니다. policy 서비스는 Hydra로 가는 요청은 검사하지 않고 통과시킵니다. Kratos 셀프서비스 플로우의 제출 요청은 다음과 같이 처리됩니다.

```mermaid
sequenceDiagram
    participant C as 클라이언트
    participant E as Envoy
    participant P as policy 서비스
    participant K as Kratos
    C->>E: POST /identity/self-service/login?flow=...
    E->>E: 경로 정규화, 본문 수신(크기 제한 적용)
    E->>P: 요청 헤더
    P-->>E: 본문 요청
    E->>P: 요청 본문
    P->>P: 검사 단계를 순서대로 실행
    alt 검사에서 거부
        P-->>E: 즉시 응답
        E-->>C: JSON 오류 응답
    else 모든 검사 통과
        P-->>E: 제거할 헤더, 수정한 본문
        E->>K: 접두사를 제거한 경로, Host는 Kratos 주소
        K-->>E: 응답
        E->>P: 응답 헤더와 본문(메일 발송 요청, 로그인, 회원 가입만)
        P-->>E: 변경 없음
        E-->>C: Set-Cookie를 제거한 응답
    end
```

policy 서비스는 셀프서비스 제출 경로로 들어온 GET 이외의 요청만 본문까지 받아 검사하고, 나머지 요청은 헤더만으로 검사합니다. 검사 단계와 순서는 [제한과 응답](limits.md#검사-순서)을 참고하세요.

### Kratos로 전달하지 않는 헤더

다음 요청 헤더는 Kratos로 전달하기 전에 제거됩니다. 그 외의 헤더는 그대로 전달됩니다.

{% include-markdown "../_generated/headers.md" %}

Kratos는 세션의 기기 정보(`devices[].ip_address`)에 `X-Forwarded-For`, `True-Client-IP`, `X-Real-IP` 등 클라이언트 주소 헤더의 값을 기록합니다. 이 헤더들은 클라이언트가 임의로 보낼 수 있으므로 기본적으로 제거하며, 헤더가 없으면 Kratos는 Envoy의 주소(`127.0.0.1:<포트>`)를 기록합니다. Kratos에 클라이언트 주소를 기록하려면 앞단 프록시가 설정하는 헤더의 이름을 `KRATOS_FORWARD_HEADERS`에 지정하세요.

### Kratos 응답

Envoy는 Kratos 응답에서 `Set-Cookie`를 제거합니다. 리다이렉트 응답은 따라가지 않고 `Location` 헤더와 함께 그대로 반환합니다. 쿠키를 사용하지 않으므로 클라이언트는 API 플로우(`/identity/self-service/<플로우>/api`)를 사용하고, 세션 토큰을 `X-Session-Token` 헤더로 보내야 합니다.

### Hydra 요청

Hydra로 가는 요청은 헤더를 제거하지 않으며, 본문을 버퍼링하지 않고 스트리밍으로 전달합니다. Kratos 요청에 적용되는 본문 크기 제한도 적용되지 않습니다.

### policy 서비스 장애

!!! danger "policy 서비스 중단 시 전체 요청 실패"
    Envoy는 policy 서비스에 연결할 수 없으면 요청을 전달하지 않고 500으로 응답합니다. Hydra로 가는 요청도 동일합니다. `/healthz`는 503으로 응답합니다.

## 관리 API 접근

게스트 계정을 생성하거나 계정을 삭제하는 애플리케이션 서버는 Kratos 관리 API를 호출해야 합니다. Envoy는 다음 요청만 Kratos 관리 API로 전달하고, `/identity/admin/` 아래의 다른 요청에는 본문 없이 404로 응답합니다. 아래 접근 방법을 설정하지 않았다면 `/identity/admin/` 아래의 모든 요청이 404입니다. Hydra 관리 API로 가는 경로는 없습니다.

{% include-markdown "../_generated/admin.md" %}

접근 방법은 두 가지이며 기본적으로 모두 비활성화되어 있습니다. policy 서비스의 검사와 요청 제한은 적용되지 않습니다.

| 방법 | 설정 | 용도 |
| --- | --- | --- |
| 관리 리스너 | `AUTH_ADMIN_LISTEN` | 별도 포트를 지정한 주소에 엽니다. 애플리케이션 서버와 내부 네트워크로 연결되는 환경에서 사용합니다 |
| 토큰으로 보호하는 관리 경로 | `ADMIN_JWT_ISSUER`, `ADMIN_JWT_JWKS_URI`, `ADMIN_JWT_AUDIENCE`, `ADMIN_JWT_SUBJECTS` | 공개 포트에서 지정한 발급자, 대상, 주체의 JWT가 있는 요청만 허용합니다. 포트를 하나만 열 수 있는 환경에서 사용합니다 |

!!! danger "관리 리스너 주소"
    관리 리스너에는 인증이 없습니다. `AUTH_ADMIN_LISTEN`에는 애플리케이션 서버만 접근할 수 있는 내부 네트워크 주소를 지정해야 합니다.

토큰으로 보호하는 관리 경로에서 토큰이 없거나 서명, 발급자, 만료 시각이 올바르지 않으면 401, 대상이나 주체가 일치하지 않으면 403으로 응답합니다. 응답 본문은 `Jwt is missing`, `Jwt is expired`처럼 원인을 나타내는 일반 텍스트입니다. 앞단 프록시 확인을 설정했다면 이 경로에도 적용됩니다.

계정 목록 조회의 다음 페이지 주소는 Kratos가 `/admin/identities?...` 형식의 경로로 반환합니다. 애플리케이션은 이 경로 앞에 `/identity`를 붙여 요청해야 합니다.

세션 만료 요청은 해당 계정에 세션이 없으면 Kratos가 404로 응답합니다.
