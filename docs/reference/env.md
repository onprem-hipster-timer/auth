# 환경 변수

운영자가 지정하는 값은 `deploy/.env`에 있습니다. Kratos와 Hydra의 설정은 `kratos.env`, `hydra.env`로 바꿉니다([설정 변경](ory.md#설정-변경)). 주소와 포트는 코드에 고정되어 있어 변경할 수 없습니다([포트](limits.md#포트)).

## 설정 항목

필수 항목이 비어 있으면 실행되지 않습니다. 값을 비워 둔 항목에는 기본값이 적용됩니다. Kubernetes에서는 `AUTH_LISTEN`, `POLICY_IMAGE`, `SMOKESCREEN_IMAGE`, `AUTH_ADMIN_LISTEN`을 사용하지 않습니다([Compose와 다른 점](containers.md#compose와-다른-점)).

{% include-markdown "../_generated/dotenv.md" %}

## 항목별 동작

값에 따른 동작과 잘못된 값을 지정했을 때의 결과입니다. "읽는 곳"이 `config`인 항목은 실행할 때 Envoy 설정과 Kratos, Hydra 추가 설정을 생성하는 단계에서 사용됩니다.

{% include-markdown "../_generated/env.md" %}

### 데이터베이스 계정

데이터베이스 계정은 두 가지 방법 중 하나로 지정합니다. 두 방법을 함께 쓰면 `config`가 해당 변수 이름을 출력하고 종료합니다.

| 방법 | `DATABASE_URL` | 서비스별 계정 항목 |
| --- | --- | --- |
| 한 계정을 함께 사용 | 계정 포함(`postgres://user:password@host:5432`) | 네 항목 모두 비움 |
| 서비스별 계정 | 계정 없음(`postgres://host:5432`) | `KRATOS_DATABASE_USER`, `KRATOS_DATABASE_PASSWORD`, `HYDRA_DATABASE_USER`, `HYDRA_DATABASE_PASSWORD` 네 항목 모두 입력 |

서비스별 계정 항목의 값은 접속 주소의 쿼리 문자열에 들어갑니다. `&`, `#`, `+`, `;`, 공백은 `%26`, `%23`, `%2B`, `%3B`, `%20`으로 적어야 하며, 그대로 적으면 `config`가 종료합니다. 서비스별 계정을 사용할 때는 `DATABASE_OPTIONS`에 `user`, `password`를 넣을 수 없습니다.

### 지원하지 않는 변수

`KRATOS_HOOK_AUTHORIZATION`에 값이 있으면 `config`가 변수 이름과 안내를 출력하고 종료합니다. 훅 요청의 `Authorization` 헤더는 auth가 발급한 액세스 토큰이므로, 이 변수를 `.env`에서 지우고 `KRATOS_HOOK_AUDIENCE`를 설정합니다([애플리케이션 훅](../features/guest.md#애플리케이션-훅)).

!!! warning "잘못된 값과 실행 실패"
    표에서 "실행되지 않는다"고 표시한 값이 잘못되어 있으면 `config`나 policy 서비스가 원인을 한 줄 출력하고 종료 코드 1로 종료합니다. policy 서비스만 종료된 경우 Envoy는 policy 서비스를 거치는 요청에 500으로 응답합니다([policy 서비스 장애](../flow/request.md#policy-서비스-장애)).
