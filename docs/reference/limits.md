# 포트와 시간 제한

## 포트

{% include-markdown "../_generated/ports.md" %}

네임스페이스 외부에서 접근할 수 있는 것은 Envoy뿐입니다. Kratos와 Hydra의 관리 API는 [관리 API](../features/admin-api.md)에서 허용한 요청만 Envoy를 통해 접근할 수 있습니다.

## Envoy의 시간과 본문 크기 제한

{% include-markdown "../_generated/envoy.md" %}

본문 크기 제한은 Kratos, Hydra, 승인 서비스로 가는 요청에 적용되며, 넘는 요청에는 Envoy가 413으로 응답합니다. 공개 리스너의 관리 경로(`/identity/admin/`)에는 적용되지 않습니다.

policy 서비스에 연결할 수 없을 때의 응답은 [policy 서비스 장애](../flow/request.md#policy-서비스-장애)를 참고하세요.
