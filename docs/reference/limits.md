# 포트와 시간 제한

## 포트

{% include-markdown "../_generated/ports.md" %}

네임스페이스 외부에서 접근할 수 있는 것은 Envoy뿐입니다. Envoy의 훅 리스너, 클라이언트 정보 리스너, DNS over HTTPS 리스너는 루프백 주소에서만 연결을 받습니다. Kratos와 Hydra의 관리 API는 [관리 API](../features/admin-api.md)에서 허용한 요청만 Envoy를 통해 접근할 수 있습니다.

## Envoy의 시간과 본문 크기 제한

{% include-markdown "../_generated/envoy.md" %}

요청 본문 크기 제한은 클라이언트 정보 리스너와 DNS over HTTPS 리스너를 뺀 모든 리스너의 모든 요청에 적용되며, 넘는 요청에는 Envoy가 413으로 응답합니다. 공개 리스너의 관리 경로는 토큰을 먼저 확인하므로, 토큰이 없거나 올바르지 않은 요청에는 본문 크기와 관계없이 401 또는 403으로 응답합니다.

policy 서비스에 연결할 수 없을 때의 응답은 [policy 서비스 장애](../flow/request.md#policy-서비스-장애)를 참고하세요.
