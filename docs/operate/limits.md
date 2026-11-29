# 상한과 응답

Envoy는 시간과 본문 크기에 상한을 두고, policy 서비스는 Kratos로 가는 요청을 정해진 순서로 검사합니다. 이 페이지의 표는 코드에서 만든 것입니다.

## Envoy의 시간·본문 상한

{% include-markdown "../_generated/envoy.md" %}

본문 상한은 Kratos로 가는 요청에만 적용합니다. Envoy는 Kratos로 가는 요청의 본문을 상한까지 다 받은 뒤에 policy 서비스에 넘기므로, policy 서비스의 답이 늦어도 상한을 넘는 본문은 같은 응답으로 끝납니다. Hydra로 가는 요청은 본문을 모으지 않습니다.

policy 서비스에 닿지 않을 때의 응답은 [구성과 요청 경로](architecture.md#policy-서비스에-닿지-않을-때)에 있습니다.

## 검사 순서

policy 서비스는 Kratos로 가는 요청을 아래 순서로 보고, 처음 걸린 단계의 응답으로 답합니다. 걸린 요청은 Kratos에 닿지 않습니다. 켜고 끄는 환경 변수가 있는 단계는 그 변수가 꺼져 있으면 건너뜁니다.

{% include-markdown "../_generated/checks.md" %}

셀프서비스 제출 경로는 아래 다섯 경로입니다. policy 서비스는 접두사를 뗀 경로에서 쿼리 문자열을 떼고, 소문자로 바꾸고, 끝 슬래시를 뗀 값으로 비교합니다.

{% include-markdown "../_generated/submit-paths.md" %}

## 요청 한도

요청 한도는 세는 단위마다 지난 창 안에 받은 제출 수를 셉니다. 거절한 제출은 세지 않습니다. 클라이언트 주소는 [앞단 프록시가 줄 것](architecture.md#앞단-프록시가-줄-것)에서 정한 대로 읽습니다.

!!! note "프로세스마다 따로 셉니다"
    세는 값은 policy 서비스 프로세스의 메모리에 있습니다. policy 서비스를 여럿 띄우면 각자 따로 세고, 다시 시작하면 처음부터 셉니다.

{% include-markdown "../_generated/rate-limits.md" %}

한도를 넘은 제출에 policy 서비스는 다음 헤더를 붙여 답합니다. 본문은 [거절 응답의 본문](#거절-응답의-본문) 표에 있습니다.

| 헤더 | 값 |
| --- | --- |
| `Retry-After` | 창 안의 가장 오래된 제출이 창을 벗어날 때까지 남은 초 |
| `X-RateLimit-Limit` | 넘은 한도 |
| `X-RateLimit-Remaining` | `0` |
| `X-RateLimit-Reset` | `Retry-After`와 같은 값 |

`RATE_LIMIT_ENABLED`를 `false`로 두면 세 한도를 모두 세지 않습니다.

## Turnstile

Turnstile 확인은 게스트 규칙(`GUEST_ENABLED`, 기본으로 꺼짐)을 켰을 때만 하는 선택 기능입니다. 게스트 제출의 `X-Turnstile-Token`은 Turnstile siteverify로 확인합니다. 한 번 받은 토큰은 다시 받지 않습니다. 받은 토큰의 SHA-256을 policy 서비스 프로세스의 메모리에 기록하고, 확인에 실패해도 기록은 남깁니다.

{% include-markdown "../_generated/turnstile.md" %}

`TURNSTILE_SECRET_KEY`가 Turnstile의 테스트용 비밀 키(늘 통과, 늘 실패, 이미 쓴 토큰)면 토큰을 기록하지 않습니다. 테스트 키의 위젯은 늘 같은 토큰을 줍니다.

## 거절 응답의 본문

policy 서비스가 바로 답하는 응답은 모두 `Content-Type: application/json`입니다.

{% include-markdown "../_generated/responses.md" %}
