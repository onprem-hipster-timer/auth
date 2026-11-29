# 설정

운영자가 지정하는 값은 모두 `deploy/.env`에 있습니다. 주소와 포트는 코드에 고정되어 있어 변경할 수 없습니다([포트](architecture.md#포트)).

## 설정 항목

필수 항목이 비어 있으면 `docker compose`가 실행되지 않습니다.

{% include-markdown "../_generated/dotenv.md" %}

## 항목별 동작

값에 따른 동작과 잘못된 값을 지정했을 때의 결과입니다. "읽는 곳"이 `config`인 항목은 실행할 때 Envoy 설정과 Kratos 추가 설정을 생성하는 단계에서 사용됩니다.

{% include-markdown "../_generated/env.md" %}

!!! warning "잘못된 값과 실행 실패"
    표에서 "실행되지 않는다"고 표시한 값이 잘못되어 있으면 `config`나 policy 서비스가 원인을 한 줄 출력하고 종료 코드 1로 종료합니다. policy 서비스만 종료된 경우 Envoy는 모든 요청에 500으로 응답합니다.

## Kratos

Kratos 설정 파일은 `deploy/kratos/kratos.yml`입니다. 각 항목의 주석에 그 설정의 용도가 적혀 있습니다.

??? note "deploy/kratos/kratos.yml"
    ```yaml
    {% include "../../deploy/kratos/kratos.yml" %}
    ```

??? note "deploy/compose.yaml의 kratos-migrate, kratos"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:kratos:start" end="# docs:kratos:end" %}
    ```

### 회원 가입과 로그인

회원 가입 직후에는 세션 토큰이 발급되지 않습니다. Kratos가 인증 코드를 메일로 보내고, 클라이언트가 그 코드를 제출해야 이메일 인증이 완료됩니다. 인증하지 않은 계정의 비밀번호 로그인은 403(`session_verified_address_required`)으로 거부되며, 이때 Kratos가 인증 코드를 다시 보냅니다.

비밀번호를 변경하거나 계정 복구를 완료하면 그 계정의 다른 세션이 모두 만료됩니다.

### 식별자 필드

policy 서비스는 요청 본문의 정해진 필드에서 식별자를 읽습니다. 로그인은 `identifier` 또는 `password_identifier`, 회원 가입은 `traits.email`, 이메일 인증과 계정 복구는 `email`입니다. identity schema(`deploy/kratos/identity.schema.json`)를 수정하더라도 이 필드는 유지해야 합니다.

### 화면 주소

`KRATOS_LOGIN_UI_URL` 등 여섯 항목은 Kratos가 브라우저를 보낼 화면의 주소입니다. API 플로우만 사용한다면 설정하지 않아도 됩니다.

### 게스트(선택)

게스트 기능을 활성화하려면 다음 조건을 충족해야 합니다.

- 게스트 schema의 id가 `KRATOS_GUEST_SCHEMA_ID`와 일치해야 합니다. `deploy/kratos/`에 포함된 schema의 id와 변수의 기본값은 모두 `guest`입니다.
- 게스트의 로그인 식별자(handle)는 `<게스트 id>@guest.invalid` 형식이어야 합니다. 게스트는 handle을 변경할 수 없습니다.
- 게스트 계정은 [관리 API](architecture.md#관리-api-접근)로 생성합니다.
- 게스트의 로그인 요청과 설정 변경 요청에는 Turnstile 토큰이 필요합니다([Turnstile](limits.md#turnstile)).

### 애플리케이션 훅(선택)

`KRATOS_HOOK_URL`을 설정하면 Kratos가 게스트 계정의 로그인 직후와 설정 변경 저장 전에 애플리케이션을 호출합니다. 애플리케이션이 거부하면 Kratos는 해당 요청을 거부합니다. 회원 계정에는 호출하지 않습니다.

| 시점 | 호출 주소 | 요청 본문 |
| --- | --- | --- |
| 게스트 로그인 직후 | `<KRATOS_HOOK_URL>/login` | `identity_id`, `schema_id` |
| 게스트 설정 변경 저장 전 | `<KRATOS_HOOK_URL>/settings/profile`, `/settings/password`, `/settings/oidc` | `identity_id`, `schema_id`, `traits` |

훅 요청에는 `KRATOS_HOOK_AUTHORIZATION`의 값이 `Authorization` 헤더로 포함됩니다. 애플리케이션은 이 값으로 요청을 확인해야 합니다.

### 메일

Kratos의 메일 발송 프로세스(courier)를 별도 프로세스로 분리해 필요할 때만 실행하는 환경이라면 `MAIL_SUBMIT_HOOK_URL`을 설정하세요. 메일 발송이 필요한 요청이 성공할 때마다 policy 서비스가 해당 URL을 호출합니다([외부 호출](logs-and-outbound.md#외부-호출)).

!!! note "인증 전 로그인의 메일"
    인증하지 않은 계정이 로그인을 시도할 때 Kratos가 보내는 인증 코드 메일에는 메일 제출 훅이 호출되지 않습니다.

## Hydra

Hydra 설정 파일은 `deploy/hydra/hydra.yml`입니다. issuer는 `AUTH_PUBLIC_URL` 뒤에 `/`를 붙인 값입니다.

??? note "deploy/hydra/hydra.yml"
    ```yaml
    {% include "../../deploy/hydra/hydra.yml" %}
    ```

??? note "deploy/compose.yaml의 hydra-migrate, hydra"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:hydra:start" end="# docs:hydra:end" %}
    ```
