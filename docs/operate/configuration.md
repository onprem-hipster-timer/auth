# 설정

운영자가 지정하는 값은 모두 `deploy/.env`에 있습니다. 주소와 포트는 코드에 고정되어 있어 변경할 수 없습니다([포트](architecture.md#포트)).

## 설정 항목

`.env`에서 지정할 수 있는 전체 항목입니다. 필수 항목이 비어 있으면 `docker compose`가 실행되지 않습니다.

{% include-markdown "../_generated/dotenv.md" %}

`AUTH_LISTEN`부터 `KRATOS_SMTP_URI`까지는 Envoy, Kratos, Hydra 컨테이너에 전달되고, 나머지는 policy 서비스에 전달됩니다. 각 값이 어느 컨테이너의 어떤 설정으로 들어가는지는 [컨테이너 구성](running.md#컨테이너-구성)의 Compose 정의에서 확인할 수 있습니다.

## policy 서비스의 환경 변수

policy 서비스가 읽는 환경 변수와 값에 따른 동작입니다. `deploy/compose.yaml`이 `.env`의 같은 이름 항목을 그대로 전달합니다.

{% include-markdown "../_generated/env.md" %}

!!! warning "잘못된 값과 실행 실패"
    표에서 "실행되지 않는다"고 표시한 값이 잘못되어 있으면 policy 서비스는 원인을 한 줄 출력하고 종료 코드 1로 종료합니다. 이 상태에서는 Envoy가 모든 요청에 500으로 응답합니다.

## Kratos

Kratos 설정 파일은 `deploy/kratos/kratos.yml`입니다. 각 항목의 주석에 그 설정이 없을 때 발생하는 문제가 적혀 있습니다. 외부 주소, 비밀 값, DSN, SMTP 주소는 `deploy/compose.yaml`이 환경 변수로 주입합니다.

!!! warning "세션 토큰 발급에 필요한 설정"
    `kratos.yml`에서 회원 가입의 `session` 훅을 제거하면 API 플로우로 가입해도 세션 토큰이 발급되지 않습니다. `use_continue_with_transitions`를 끄면 API 플로우에서 복구 코드를 제출할 때 422 오류가 발생합니다.

??? note "deploy/kratos/kratos.yml"
    ```yaml
    {% include "../../deploy/kratos/kratos.yml" %}
    ```

??? note "deploy/compose.yaml의 kratos-migrate, kratos"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:kratos:start" end="# docs:kratos:end" %}
    ```

### 식별자 필드

policy 서비스는 요청 본문의 정해진 필드에서 식별자를 읽습니다. 로그인은 `identifier` 또는 `password_identifier`, 회원 가입은 `traits.email`, 이메일 인증과 계정 복구는 `email`입니다. identity schema(`deploy/kratos/identity.schema.json`)를 수정하더라도 이 필드는 유지해야 합니다.

### 게스트(선택)

게스트 기능은 기본적으로 비활성화되어 있습니다. 활성화하려면 다음 조건을 충족해야 합니다.

- 게스트 schema의 id가 `KRATOS_GUEST_SCHEMA_ID`와 일치해야 합니다. `deploy/kratos/`에 포함된 schema의 id와 변수의 기본값은 모두 `guest`입니다.
- 게스트의 로그인 식별자는 `<게스트 id>@guest.invalid` 형식이어야 합니다(`deploy/kratos/guest.schema.json`의 `traits.handle`).
- 게스트 계정은 Kratos 관리 API의 `/admin/identities`로 생성합니다. policy 서비스는 게스트 계정을 생성하지 않습니다.
- 게스트의 로그인 요청과 설정 변경 요청에는 Turnstile 토큰이 필요합니다([Turnstile](limits.md#turnstile)).

### 메일

메일은 Kratos가 `KRATOS_SMTP_URI`의 SMTP 서버로 직접 발송하므로 별도로 설정할 것이 없습니다.

Kratos의 메일 발송 프로세스(courier)를 별도 프로세스로 분리해 필요할 때만 실행하는 환경이라면 `MAIL_SUBMIT_HOOK_URL`을 설정하세요. 메일 발송이 필요한 요청이 성공할 때마다 policy 서비스가 해당 URL을 호출합니다([외부 호출](logs-and-outbound.md#외부-호출)).

## Hydra

Hydra 설정 파일은 `deploy/hydra/hydra.yml`입니다. issuer, 비밀 값, DSN은 `deploy/compose.yaml`이 환경 변수로 주입합니다.

??? note "deploy/hydra/hydra.yml"
    ```yaml
    {% include "../../deploy/hydra/hydra.yml" %}
    ```

??? note "deploy/compose.yaml의 hydra-migrate, hydra"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:hydra:start" end="# docs:hydra:end" %}
    ```

issuer는 `AUTH_PUBLIC_URL` 뒤에 `/`를 붙인 값입니다. discovery 문서(`/.well-known/openid-configuration`)의 `jwks_uri`는 issuer 아래의 `/.well-known/jwks.json`이며 Envoy를 통해 접근할 수 있습니다. `/identity/.well-known/openid-configuration`은 Kratos로 전달되므로 404가 반환됩니다.
