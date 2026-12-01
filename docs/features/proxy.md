# 앞단 프록시와 CORS

## 앞단 프록시 요구 사항

Envoy는 평문 HTTP만 받습니다. TLS는 Envoy 앞단의 프록시에서 처리해야 합니다.

| 항목 | 설정 | 동작 |
| --- | --- | --- |
| 프로토콜 | 없음 | Envoy는 `X-Forwarded-Proto`를 `http`로 설정해 Kratos와 Hydra로 전달합니다. 클라이언트가 보낸 값은 사용하지 않습니다. Kratos와 Hydra의 공개 주소는 `AUTH_PUBLIC_URL`이 정합니다 |
| 클라이언트 주소 | `CLIENT_IP_HEADER` | Envoy가 이 헤더의 값을 클라이언트 주소로 사용합니다. 요청 제한, 접근 로그, Kratos와 Hydra로 전달하는 `True-Client-Ip`에 이 주소가 쓰입니다([클라이언트 주소](#클라이언트-주소)) |
| 앞단 프록시 확인 | `ORIGIN_HEADER_NAME`, `ORIGIN_HEADER_VALUE` | 앞단 프록시를 거치지 않은 요청을 거부할 때 사용합니다. 설정하면 이 헤더의 값이 일치하지 않는 요청에 Envoy가 403(본문 `RBAC: access denied`)으로 응답합니다. 헤더는 Kratos와 Hydra로 전달하기 전에 제거됩니다 |

Envoy는 `X-Request-Id`를 새로 만들어 전달하고, 클라이언트가 보낸 `x-envoy-`로 시작하는 헤더는 제거합니다.

### 클라이언트 주소

Envoy는 요청마다 클라이언트 주소를 하나 정합니다.

| `CLIENT_IP_HEADER` | 클라이언트 주소 |
| --- | --- |
| 설정하지 않음 | Envoy에 연결한 쪽의 주소 |
| 설정함 | 그 헤더의 값. 값은 IP 주소 하나여야 합니다 |

`CLIENT_IP_HEADER`를 설정했더라도 다음 경우에는 Envoy에 연결한 쪽의 주소를 사용합니다.

- 헤더가 없거나 값이 비어 있음
- 값이 IP 주소가 아님
- 값이 쉼표로 구분한 목록이거나 포트가 붙어 있음(`203.0.113.5, 198.51.100.7`, `203.0.113.5:443`)

같은 이름의 헤더가 여러 줄이면 첫 줄을 사용합니다.

!!! warning "앞단 프록시의 헤더 설정"
    앞단 프록시는 `CLIENT_IP_HEADER`로 지정한 헤더를 덮어써야 합니다. 값을 덧붙이거나 헤더 줄을 추가하는 프록시에서는 클라이언트가 보낸 값이 남습니다.

    `CLIENT_IP_HEADER`를 설정하지 않으면 앞단 프록시를 거친 요청의 클라이언트 주소가 모두 프록시의 주소가 되어, 전체 클라이언트가 [요청 제한](rate-limits.md) 하나를 나눠 쓰게 됩니다.

Kratos와 Hydra로 가는 요청에서는 클라이언트가 보낸 주소 헤더를 제거하고 Envoy가 정한 주소를 `True-Client-Ip`에 넣습니다([Kratos와 Hydra로 전달하는 헤더](../flow/request.md#kratos와-hydra로-전달하는-헤더)). Kratos는 이 값을 세션의 기기 정보(`devices[].ip_address`)에 기록합니다.

## 교차 출처 요청(CORS)

웹 클라이언트가 다른 출처에서 요청한다면 `CORS_ALLOWED_ORIGINS`에 그 출처를 지정합니다. 설정하면 Envoy가 사전 요청(preflight)에 직접 응답하고, policy 서비스의 거부 응답과 Envoy의 오류 응답을 포함한 모든 응답에 CORS 헤더를 추가합니다. 지정한 출처에는 쿠키를 포함한 요청(`credentials: 'include'`)을 허용합니다.

| 항목 | 값 |
| --- | --- |
| 허용 메서드 | `GET`, `POST`, `DELETE` |
| 허용 요청 헤더 | `Content-Type`, `Accept`, `Authorization`, `X-Session-Token`, `X-Turnstile-Token` |
| 공개 응답 헤더 | `Retry-After` |

!!! note "앞단 프록시 확인과의 순서"
    앞단 프록시 확인이 먼저 적용됩니다. 여기서 거부된 403 응답에는 CORS 헤더가 없습니다.
