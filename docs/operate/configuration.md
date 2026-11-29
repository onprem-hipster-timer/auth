# 설정

템플릿에서 운영자가 정하는 값은 `deploy/.env`의 변수입니다([템플릿으로 띄우기](running.md#2-값-채우기)). 이 페이지는 그 값이 어디로 가는지와, 템플릿의 Kratos·Hydra 설정이 무엇을 정하는지 보입니다. 주소와 포트는 코드에 고정돼 있어 바꿀 수 없습니다([포트](architecture.md#포트)).

## policy 서비스의 환경 변수

{% include-markdown "../_generated/env.md" %}

템플릿은 이 가운데 `CLIENT_IP_HEADER`, `KRATOS_FORWARD_HEADERS`, `GUEST_ENABLED`, `TURNSTILE_SECRET_KEY`를 `.env`에서 넘깁니다. 나머지는 기본값을 씁니다.

!!! warning "시작하지 못하는 값"
    위 표에서 "시작하지 않는다"고 한 값이 잘못되면 policy 서비스는 이유를 한 줄 남기고 종료 코드 1로 끝납니다. 그동안 Envoy는 모든 요청에 500으로 답합니다.

## Kratos

템플릿의 Kratos 설정은 `deploy/kratos/kratos.yml`입니다. 줄마다 붙은 주석이 그 설정이 없을 때 끝나는 모습을 적습니다. 바깥 주소, 비밀 값, DSN, SMTP는 `deploy/compose.yaml`이 환경 변수로 넣습니다.

!!! warning "세션 토큰을 돌려주는 설정"
    `kratos.yml`에서 가입의 `session` 훅을 빼면 API 플로우 가입이 세션 토큰 없이 끝나고, `use_continue_with_transitions`를 끄면 API 플로우의 복구 코드 제출이 422로 끝납니다.

??? note "deploy/kratos/kratos.yml"
    ```yaml
    {% include "../../deploy/kratos/kratos.yml" %}
    ```

??? note "deploy/compose.yaml의 kratos-migrate, kratos"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:kratos:start" end="# docs:kratos:end" %}
    ```

### 식별자의 자리

policy 서비스는 제출의 식별자를 정해진 자리에서 읽습니다. 로그인은 `identifier`(또는 `password_identifier`), 가입은 `traits.email`, 인증과 복구는 `email`입니다. identity schema를 바꿀 때는 이 자리를 지킵니다(`deploy/kratos/identity.schema.json`).

### 게스트(선택)

게스트 규칙은 기본으로 꺼져 있습니다. 켜면 다음이 필요합니다.

- 게스트 schema의 id가 `KRATOS_GUEST_SCHEMA_ID`와 같아야 합니다. 템플릿의 schema id와 기본값은 모두 `guest`입니다.
- 게스트의 로그인 식별자는 `<게스트 id>@guest.invalid` 꼴의 handle입니다(`deploy/kratos/guest.schema.json`의 `traits.handle`).
- policy 서비스는 게스트 identity를 만들지 않습니다. Kratos 관리 API의 `/admin/identities`로 만듭니다.
- 게스트 로그인과 게스트 세션의 설정 제출에는 Turnstile 토큰이 필요합니다([Turnstile](limits.md#turnstile)).

### 메일

템플릿의 Kratos는 `--watch-courier`로 큐의 메일을 `KRATOS_SMTP_URI`로 직접 보냅니다. 메일을 보내려고 따로 할 일은 없습니다.

Kratos의 courier를 필요할 때만 띄우는 별도 프로세스로 돌리는 배포에서는 `MAIL_SUBMIT_HOOK_URL`을 정합니다. policy 서비스는 메일을 큐에 넣는 제출이 성공할 때마다 그 URL로 POST를 한 번 보냅니다([바깥으로 보내는 요청](logs-and-outbound.md#바깥으로-보내는-요청)).

## Hydra

템플릿의 Hydra 설정은 `deploy/hydra/hydra.yml`입니다. issuer, 비밀 값, DSN은 `deploy/compose.yaml`이 환경 변수로 넣습니다.

??? note "deploy/hydra/hydra.yml"
    ```yaml
    {% include "../../deploy/hydra/hydra.yml" %}
    ```

??? note "deploy/compose.yaml의 hydra-migrate, hydra"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:hydra:start" end="# docs:hydra:end" %}
    ```

issuer는 `AUTH_PUBLIC_URL`에 `/`를 붙인 값입니다. `/.well-known/openid-configuration`의 `jwks_uri`는 그 아래 `/.well-known/jwks.json`이 되어 Envoy를 거쳐 받을 수 있습니다. `/identity/.well-known/openid-configuration`은 Kratos로 가서 404입니다.
