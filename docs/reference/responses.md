# 오류 응답

policy 서비스가 요청을 거부할 때와 Envoy가 요청 제한을 적용할 때의 응답입니다.

{% include-markdown "../_generated/responses.md" %}

429는 Envoy가 응답하며 `Retry-After` 헤더가 함께 반환됩니다([제한을 초과한 요청](../features/rate-limits.md#제한-초과-요청)).

경로에 퍼센트 인코딩된 슬래시나 역슬래시가 있는 요청에는 Envoy가 본문 없이 400으로 응답합니다([경로 구분](../flow/request.md#경로-구분)).

전달하는 대상이 없는 경로의 요청에는 Envoy가 본문 없이 404로 응답합니다([경로 구분](../flow/request.md#경로-구분)).

`client_id`가 `https://` 주소인 인가 요청에 policy 서비스가 답하는 `invalid_client`는 [확인하지 못한 인가 요청](../features/client-id-metadata.md#확인하지-못한-인가-요청)에, 토큰 요청에 답하는 `invalid_client`와 `temporarily_unavailable`은 [거절한 토큰 요청](../features/client-id-metadata.md#거절한-토큰-요청)에 있습니다.
