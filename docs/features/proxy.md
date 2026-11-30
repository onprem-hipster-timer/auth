# 앞단 프록시와 CORS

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

웹 클라이언트가 다른 출처에서 요청한다면 `CORS_ALLOWED_ORIGINS`에 그 출처를 지정합니다. 설정하면 Envoy가 사전 요청(preflight)에 직접 응답하고, policy 서비스의 거부 응답과 Envoy의 오류 응답을 포함한 모든 응답에 CORS 헤더를 추가합니다. 지정한 출처에는 쿠키를 포함한 요청(`credentials: 'include'`)을 허용합니다.

| 항목 | 값 |
| --- | --- |
| 허용 메서드 | `GET`, `POST`, `DELETE` |
| 허용 요청 헤더 | `Content-Type`, `Accept`, `Authorization`, `X-Session-Token`, `X-Turnstile-Token` |
| 공개 응답 헤더 | `Retry-After` |

!!! note "앞단 프록시 확인과의 순서"
    앞단 프록시 확인이 먼저 적용됩니다. 여기서 거부된 403 응답에는 CORS 헤더가 없습니다.
