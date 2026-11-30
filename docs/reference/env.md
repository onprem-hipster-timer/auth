# 환경 변수

운영자가 지정하는 값은 `deploy/.env`에 있습니다. Kratos와 Hydra의 설정은 `kratos.env`, `hydra.env`로 바꿉니다([설정 변경](ory.md#설정-변경)). 주소와 포트는 코드에 고정되어 있어 변경할 수 없습니다([포트](limits.md#포트)).

## 설정 항목

필수 항목이 비어 있으면 `docker compose`가 실행되지 않습니다.

{% include-markdown "../_generated/dotenv.md" %}

## 항목별 동작

값에 따른 동작과 잘못된 값을 지정했을 때의 결과입니다. "읽는 곳"이 `config`인 항목은 실행할 때 Envoy 설정과 Kratos, Hydra 추가 설정을 생성하는 단계에서 사용됩니다.

{% include-markdown "../_generated/env.md" %}

!!! warning "잘못된 값과 실행 실패"
    표에서 "실행되지 않는다"고 표시한 값이 잘못되어 있으면 `config`나 policy 서비스가 원인을 한 줄 출력하고 종료 코드 1로 종료합니다. policy 서비스만 종료된 경우 Envoy는 policy 서비스가 검사하는 Kratos 요청에 500으로 응답합니다([policy 서비스 장애](../flow/request.md#policy-서비스-장애)).
