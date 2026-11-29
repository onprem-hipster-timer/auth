# 제한과 응답

Envoy는 요청 처리 시간과 본문 크기를 제한하고, policy 서비스는 Kratos로 가는 요청을 정해진 순서로 검사합니다.

## Envoy의 시간 및 본문 크기 제한

{% include-markdown "../_generated/envoy.md" %}

본문 크기 제한은 Kratos로 가는 요청에만 적용됩니다. Envoy는 본문을 모두 수신한 뒤에 policy 서비스를 호출하므로, 제한을 초과한 요청은 policy 서비스의 응답 속도와 관계없이 같은 응답을 받습니다. Hydra로 가는 요청은 본문을 버퍼링하지 않습니다.

policy 서비스에 연결할 수 없을 때의 응답은 [구성과 요청 경로](architecture.md#policy-서비스-장애)를 참고하세요.

## 검사 순서

policy 서비스는 Kratos로 가는 요청을 아래 순서로 검사하며, 처음으로 거부한 단계의 응답을 반환합니다. 거부된 요청은 Kratos로 전달되지 않습니다. 환경 변수로 비활성화한 단계는 건너뜁니다.

{% include-markdown "../_generated/checks.md" %}

셀프서비스 제출 경로는 다음 다섯 가지입니다. policy 서비스는 `/identity` 접두사와 쿼리 문자열, 끝의 슬래시를 제거하고 소문자로 변환한 경로로 비교합니다.

{% include-markdown "../_generated/submit-paths.md" %}

## 요청 제한

집계 단위별로 일정 시간 동안 허용한 요청 수를 셉니다. 거부한 요청은 집계에 포함하지 않습니다. 클라이언트 주소는 [앞단 프록시 요구 사항](architecture.md#앞단-프록시-요구-사항)에 따라 결정됩니다.

!!! note "프로세스 단위 집계"
    집계 값은 기본적으로 policy 서비스 프로세스의 메모리에 저장됩니다. policy 서비스를 여러 개 실행하면 각각 따로 집계하며, 재시작하면 집계가 초기화됩니다.

{% include-markdown "../_generated/rate-limits.md" %}

제한을 초과한 요청에는 다음 헤더가 포함된 응답을 반환합니다. 응답 본문은 [오류 응답 본문](#오류-응답-본문)을 참고하세요.

| 헤더 | 값 |
| --- | --- |
| `Retry-After` | 다시 요청할 수 있을 때까지 남은 시간(초) |
| `X-RateLimit-Limit` | 초과한 제한의 허용 횟수 |
| `X-RateLimit-Remaining` | `0` |
| `X-RateLimit-Reset` | `Retry-After`와 같은 값 |

`RATE_LIMIT_ENABLED`를 `false`로 설정하면 세 가지 요청 제한이 모두 비활성화됩니다.

## Turnstile

Turnstile 검증은 게스트 기능(`GUEST_ENABLED`, 기본값 비활성화)을 활성화했을 때만 동작하는 선택 기능입니다. 게스트 요청의 `X-Turnstile-Token` 헤더 값을 Turnstile siteverify로 검증합니다. 한 번 사용된 토큰은 다시 사용할 수 없습니다. 사용된 토큰의 SHA-256 해시를 policy 서비스 프로세스의 메모리에 저장하며, 검증에 실패한 토큰도 사용된 것으로 처리합니다.

{% include-markdown "../_generated/turnstile.md" %}

`TURNSTILE_SECRET_KEY`가 Turnstile의 테스트용 비밀 키(항상 성공, 항상 실패, 이미 사용된 토큰)인 경우에는 토큰을 저장하지 않습니다. 테스트용 키를 사용하면 위젯이 항상 같은 토큰을 발급하기 때문입니다.

## 오류 응답 본문

policy 서비스가 직접 반환하는 응답의 `Content-Type`은 모두 `application/json`입니다.

{% include-markdown "../_generated/responses.md" %}
