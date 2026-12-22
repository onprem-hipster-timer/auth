# 검사 순서

policy 서비스는 Envoy가 보낸 Kratos 요청([요청 처리 Flow](request.md#요청-처리-flow))을 아래 순서로 검사하며, 처음으로 거부한 단계의 응답을 반환합니다. 환경 변수로 비활성화한 단계는 건너뜁니다. [요청 제한](../features/rate-limits.md)은 Envoy가 적용하며, 클라이언트 주소별 제한은 아래 검사보다 먼저, 식별자별 제한은 아래 검사를 모두 통과한 뒤에 적용됩니다.

{% include-markdown "../_generated/checks-flow.md" %}

{% include-markdown "../_generated/checks.md" %}

셀프서비스 제출 경로는 다음 다섯 가지입니다. policy 서비스는 `/identity` 접두사와 쿼리 문자열, 끝의 슬래시를 제거하고 소문자로 변환한 경로로 비교합니다.

{% include-markdown "../_generated/submit-paths.md" %}

본문 형식 단계가 받는 `method`와 필드, Kratos로 전달되는 본문의 형태는 [제출 본문](../reference/submit-bodies.md)에 있습니다.
