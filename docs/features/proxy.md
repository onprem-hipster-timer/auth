# 앞단 프록시와 CORS

## 앞단 프록시 요구 사항

Envoy는 평문 HTTP만 받습니다. TLS는 Envoy 앞단의 프록시에서 처리해야 합니다.

| 항목 | 설정 | 동작 |
| --- | --- | --- |
| 프로토콜 | `TRUSTED_PROXY_HOPS` | 0이면 Envoy가 `X-Forwarded-Proto`를 `http`로 설정해 전달합니다. 1 이상이면 앞단 프록시가 보낸 값을 그대로 전달하고, 없으면 `http`로 설정합니다. Kratos와 Hydra의 공개 주소는 `AUTH_PUBLIC_URL`이 정합니다 |
| 클라이언트 주소 | `TRUSTED_PROXY_HOPS` | Envoy가 `X-Forwarded-For`에서 클라이언트 주소를 정합니다. 요청 제한과 접근 로그에 이 주소가 쓰입니다([클라이언트 주소](#클라이언트-주소)) |
| 앞단 프록시 확인 | `ORIGIN_HEADER_NAME`, `ORIGIN_HEADER_VALUE` | 앞단 프록시를 거치지 않은 요청을 거부할 때 사용합니다. 설정하면 이 헤더의 값이 일치하지 않는 요청에 Envoy가 403(본문 `RBAC: access denied`)으로 응답합니다. `/health/alive`와 `/health/ready`에는 이 헤더가 없어도 됩니다. 헤더는 Kratos와 Hydra로 전달하기 전에 제거됩니다 |

Envoy는 `X-Request-Id`를 새로 만들어 전달하고, 클라이언트가 보낸 `x-envoy-`로 시작하는 헤더는 제거합니다.

### 클라이언트 주소

Envoy는 요청마다 클라이언트 주소를 하나 정합니다. `TRUSTED_PROXY_HOPS`에는 Envoy 앞에서 `X-Forwarded-For`에 주소를 덧붙이는 프록시의 수를 지정합니다. 기본값은 0입니다.

| `TRUSTED_PROXY_HOPS` | 구성 | 클라이언트 주소 |
| --- | --- | --- |
| 0 | 앞단 프록시 없음 | Envoy에 연결한 쪽의 주소. `X-Forwarded-For`는 사용하지 않습니다 |
| 1 | 로드 밸런서 하나 | `X-Forwarded-For`의 오른쪽에서 첫 번째 항목 |
| 2 | CDN과 로드 밸런서처럼 프록시 둘 | `X-Forwarded-For`의 오른쪽에서 두 번째 항목 |

각 프록시는 자신에게 연결한 쪽의 주소를 `X-Forwarded-For` 끝에 덧붙이므로, 프록시 수만큼 오른쪽에서 세면 가장 바깥 프록시가 본 클라이언트 주소가 됩니다. 클라이언트가 직접 보낸 항목은 그보다 왼쪽에 있어 사용되지 않습니다.

```
클라이언트(203.0.113.7)가 X-Forwarded-For: 1.1.1.1을 보내고 로드 밸런서 하나를 거친 요청
X-Forwarded-For: 1.1.1.1, 203.0.113.7    →  TRUSTED_PROXY_HOPS=1이면 203.0.113.7
```

다음 경우에는 Envoy에 연결한 쪽(가장 가까운 프록시)의 주소를 사용합니다.

- `X-Forwarded-For`가 없거나 항목이 `TRUSTED_PROXY_HOPS`보다 적음
- 선택된 항목이 IP 주소가 아니거나 포트가 붙어 있음(`203.0.113.7:443`)

!!! warning "TRUSTED_PROXY_HOPS와 실제 프록시 수"
    값은 실제로 `X-Forwarded-For`에 덧붙이는 프록시의 수와 같아야 하고, Envoy는 그 프록시들을 거쳐서만 접근할 수 있어야 합니다.

    - 실제보다 크게 지정하면 클라이언트가 보낸 항목이 클라이언트 주소로 사용됩니다.
    - 실제보다 작게 지정하면 프록시의 주소가 클라이언트 주소가 되어, 전체 클라이언트가 [요청 제한](rate-limits.md) 하나를 나눠 쓰게 됩니다.
    - 프록시가 `X-Forwarded-For`를 덧붙이지 않고 바꿔 쓰는 경우에도 그 프록시를 하나로 셉니다.

Envoy는 받은 `X-Forwarded-For`에 자신에게 연결한 쪽의 주소를 덧붙여 Kratos와 Hydra로 전달합니다([Kratos와 Hydra로 전달하는 헤더](../flow/request.md#kratos와-hydra-전달-헤더)).

## 교차 출처 요청(CORS)

웹 클라이언트가 다른 출처에서 요청한다면 `CORS_ALLOWED_ORIGINS`에 그 출처를 지정합니다. 설정하면 Envoy가 사전 요청(preflight)에 직접 응답하고, policy 서비스의 거부 응답과 Envoy의 오류 응답을 포함한 모든 응답에 CORS 헤더를 추가합니다. 지정한 출처에는 쿠키를 포함한 요청(`credentials: 'include'`)을 허용합니다.

| 항목 | 값 |
| --- | --- |
| 허용 메서드 | `GET`, `POST`, `DELETE` |
| 허용 요청 헤더 | `Content-Type`, `Accept`, `Authorization`, `X-Session-Token`, `X-Turnstile-Token` |
| 공개 응답 헤더 | `Retry-After` |

!!! note "앞단 프록시 확인과의 순서"
    앞단 프록시 확인이 먼저 적용됩니다. 여기서 거부된 403 응답에는 CORS 헤더가 없습니다.
