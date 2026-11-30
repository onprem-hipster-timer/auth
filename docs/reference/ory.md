# Kratos와 Hydra 설정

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


### 식별자 필드

policy 서비스는 요청 본문의 정해진 필드에서 식별자를 읽습니다. 로그인은 `identifier` 또는 `password_identifier`, 회원 가입은 `traits.email`, 이메일 인증과 계정 복구는 `email`입니다. identity schema(`deploy/kratos/identity.schema.json`)를 수정하더라도 이 필드는 유지해야 합니다.

`identifier`, `password_identifier`, `email`은 JSON 문자열이어야 합니다. `traits` 안의 값은 형식을 확인하지 않고 전달하며 identity schema가 검증합니다([제출 본문](submit-bodies.md)).

### 로그인 방식

`kratos.yml`에서 로그인 방식(`selfservice.methods`)을 새로 활성화해도 policy 서비스 설정은 바꾸지 않습니다. 활성화한 뒤에는 [method 활성화 후 확인](submit-bodies.md#method-활성화-후-확인)을 따르세요.

### 화면 주소

`KRATOS_LOGIN_UI_URL` 등 여섯 항목은 Kratos가 브라우저를 보낼 화면의 주소입니다. `KRATOS_LOGIN_UI_URL`은 Hydra가 인가 요청에서 브라우저를 보내는 로그인 화면의 주소(`urls.login`)로도 사용됩니다([로그인](../flow/login.md#인가-코드-flow)).

### config가 추가하는 설정

`KRATOS_HOOK_URL`을 설정하면 `config`가 `kratos.yml` 뒤에 읽는 추가 설정을 만듭니다. Kratos는 뒤에 읽은 파일의 훅 목록으로 앞 파일의 목록을 통째로 바꾸므로, 추가 설정에는 `kratos.yml`의 훅도 다시 들어 있습니다. Jsonnet은 base64로 들어가며, 아래 상자에서 원문을 확인할 수 있습니다.

아래는 설정했을 때의 예시입니다(`KRATOS_HOOK_URL=https://app.example.com/kratos-hooks`, `KRATOS_GUEST_SCHEMA_ID=guest`).

{% include-markdown "../_generated/kratos-extra.md" %}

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
