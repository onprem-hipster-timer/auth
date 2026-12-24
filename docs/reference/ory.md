# Kratos와 Hydra 설정

Kratos와 Hydra의 설정은 네 곳에서 정해지며, 위에 있는 것이 우선합니다.

| 정하는 곳 | 내용 | 바꾸는 방법 |
| --- | --- | --- |
| `.env`의 값으로 auth가 정하는 설정 | 데이터베이스, 비밀 값, 주소, 토큰 유효 시간 | `.env`의 [설정 항목](env.md#설정-항목) |
| `kratos.env`, `hydra.env` | 운영자가 바꾸는 설정 | [설정 변경](#설정-변경) |
| `config`가 만드는 추가 설정 | policy 서비스와 인가 서비스가 기대는 설정 | 바꿀 수 없습니다([고정된 설정](#고정된-설정)) |
| `kratos.yml`, `hydra.yml` | 그 밖의 기본값 | 파일을 수정하거나 `kratos.env`, `hydra.env`로 바꿉니다 |

## 설정 변경

Kratos와 Hydra는 설정 키를 환경 변수로도 읽습니다. 변수 이름은 설정 키를 대문자로 바꾸고 `.`을 `_`로 바꾼 이름입니다(`session.lifespan`은 `SESSION_LIFESPAN`). 설정 키의 목록은 Kratos와 Hydra의 설정 문서에 있습니다.

배포 디렉터리에서 예시 파일을 복사한 뒤 바꿀 줄의 주석을 지우고 값을 입력합니다. 파일이 없으면 기본값으로 실행됩니다.

```bash
cp "$DEPLOY/kratos/kratos.env.example" "$DEPLOY/kratos/kratos.env"
cp "$DEPLOY/hydra/hydra.env.example" "$DEPLOY/hydra/hydra.env"
```

| 파일 | 읽는 서비스 |
| --- | --- |
| `kratos/kratos.env` | `kratos` |
| `hydra/hydra.env` | `hydra` |

### 유효 시간

`kratos.env`로 바꿀 수 있는 유효 시간입니다.

| 변수 | 기본값 | 내용 |
| --- | --- | --- |
| `SESSION_LIFESPAN` | `720h` | 세션의 유효 시간 |
| `SESSION_EARLIEST_POSSIBLE_EXTEND` | `24h` | 세션 연장 요청을 처리하는 기준. 만료까지 이 시간보다 적게 남았을 때만 연장합니다 |
| `SELFSERVICE_FLOWS_LOGIN_LIFESPAN` | `10m` | 로그인 플로우의 유효 시간 |
| `SELFSERVICE_FLOWS_REGISTRATION_LIFESPAN` | `10m` | 회원 가입 플로우의 유효 시간 |
| `SELFSERVICE_FLOWS_RECOVERY_LIFESPAN` | `15m` | 계정 복구 플로우의 유효 시간 |
| `SELFSERVICE_METHODS_CODE_CONFIG_LIFESPAN` | `15m` | 메일로 보낸 코드의 유효 시간 |
| `SELFSERVICE_FLOWS_SETTINGS_PRIVILEGED_SESSION_MAX_AGE` | `15m` | 로그인 후 비밀번호 등 보호된 항목을 바꿀 수 있는 시간 |

`SELFSERVICE_FLOWS_RECOVERY_LIFESPAN`과 `SELFSERVICE_METHODS_CODE_CONFIG_LIFESPAN`은 함께, 같은 값으로 설정해야 합니다. 액세스 토큰과 리프레시 토큰의 유효 시간은 `.env`의 `ACCESS_TOKEN_TTL`, `REFRESH_TOKEN_TTL`로 바꿉니다.

### 사용 불가 변수

`config`는 시작할 때 두 파일을 검사합니다. 아래에 해당하는 줄이 있으면 파일과 변수 이름, 이유를 한 줄 출력하고 종료하며 서비스는 시작되지 않습니다.

| 경우 | 출력 |
| --- | --- |
| [고정된 설정](#고정된-설정)을 바꾸는 변수. 그 설정의 상위나 하위 키를 가리키는 변수도 해당합니다 | `kratos.env의 SELFSERVICE_FLOWS_RECOVERY_USE: config가 정하는 설정(selfservice.flows.recovery.use)을 바꾸므로 쓸 수 없음` |
| `.env`의 값으로 auth가 정하는 변수 | `kratos.env의 dsn: auth가 정하는 설정(DSN)을 바꾸므로 쓸 수 없음` |
| 같은 설정을 가리키는 변수 둘 | `kratos.env의 A와 B가 같은 설정(session.lifespan)을 가리킴` |
| 계정 복구 플로우와 코드의 유효 시간 중 하나만 있거나 값이 다름 | `kratos.env는 SELFSERVICE_FLOWS_RECOVERY_LIFESPAN와 SELFSERVICE_METHODS_CODE_CONFIG_LIFESPAN를 함께 같은 값으로 설정해야 함` |
| 읽을 수 없는 파일 | `kratos.env를 env_file 형식으로 읽을 수 없음` |

변수 이름은 대소문자를 구분하지 않고 비교합니다. 출력은 `config`의 로그에서 확인합니다.

=== "Compose"

    ```bash
    docker compose -f "$DEPLOY/compose.yaml" logs config
    ```

=== "Kubernetes"

    ```bash
    kubectl logs -l app.kubernetes.io/name=auth -c config
    ```

## 고정된 설정

policy 서비스와 인가 서비스가 기대는 설정은 `config`가 코드에서 만들어 Kratos와 Hydra에 넘깁니다. `kratos.yml`이나 `hydra.yml`에서 같은 키를 수정해도 적용되지 않으며, `kratos.env`와 `hydra.env`에는 쓸 수 없습니다.

### Kratos

{% include-markdown "../_generated/fixed-settings.md" start="<!-- fixed-settings:kratos:start -->" end="<!-- fixed-settings:kratos:end -->" %}

`SECOND_FACTOR_ENABLED`를 켜면 다음 설정이 더해집니다([2단계 인증](../features/second-factor.md)).

{% include-markdown "../_generated/fixed-settings.md" start="<!-- fixed-settings:kratos-second-factor:start -->" end="<!-- fixed-settings:kratos-second-factor:end -->" %}

### Hydra

{% include-markdown "../_generated/fixed-settings.md" start="<!-- fixed-settings:hydra:start -->" end="<!-- fixed-settings:hydra:end -->" %}

`clients.http.disallow_private_ip_ranges`, `clients.http.private_ip_exception_urls`, `oauth2.pkce.enforced`는 `CLIENT_ID_METADATA_ENABLED`를 켰을 때만 정합니다([URL client_id](../features/client-id-metadata.md)).

## Kratos

Kratos 설정 파일은 `deploy/kratos/kratos.yml`입니다. 각 항목의 주석에 그 설정의 용도가 적혀 있습니다.

??? note "deploy/kratos/kratos.yml"
    ```yaml
    {% include "../../deploy/kratos/kratos.yml" %}
    ```

??? note "deploy/compose.yaml의 kratos-migrate, kratos, kratos-cleanup"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:kratos:start" end="# docs:kratos:end" %}
    ```


### 식별자 필드

policy 서비스는 요청 본문의 정해진 필드에서 식별자를 읽습니다. 로그인은 `identifier` 또는 `password_identifier`, 회원 가입은 `traits.email`, 이메일 인증과 계정 복구는 `email`입니다. identity schema(`deploy/kratos/identity.schema.json`)를 수정하더라도 이 필드는 유지해야 합니다.

`identifier`, `password_identifier`, `email`은 JSON 문자열이어야 합니다. `traits` 안의 값은 형식을 확인하지 않고 전달하며 identity schema가 검증합니다([제출 본문](submit-bodies.md)).

### 로그인 방식

`kratos.yml`에서 로그인 방식(`selfservice.methods`)을 새로 활성화해도 policy 서비스 설정은 바꾸지 않습니다. 활성화한 뒤에는 [method 활성화 후 확인](submit-bodies.md#method-활성화-후-확인)을 따르세요.

새로 활성화한 방식에는 다음 제한이 있습니다.

- 설정 변경 요청은 `password`, 게스트 세션의 `profile`, `SECOND_FACTOR_ENABLED`를 켰을 때 회원 세션의 `totp`, `lookup_secret`만 Kratos로 전달됩니다. 패스키 추가처럼 설정 화면에서 다른 `method`로 제출하는 요청은 403(`settings_require_email_recovery`)으로 거부됩니다([검사 순서](../flow/checks.md)).
- TOTP와 복구 코드(`lookup_secret`)는 `kratos.env`로 켜지 않고 `SECOND_FACTOR_ENABLED`로 켭니다([2단계 인증](../features/second-factor.md)).
- 로그인, 회원 가입, 설정 변경 뒤에 실행되는 훅은 아래 표에서 "config가 정함"으로 표시된 `method`에만 설정됩니다. "config가 정하지 않음"인 `method`에는 훅이 없으므로, 이메일 인증을 마치지 않은 계정의 로그인을 거부하는 훅(`require_verified_address`)도 적용되지 않습니다.

### method별 훅

{% include-markdown "../_generated/hook-points.md" start="<!-- hook-points:start -->" end="<!-- hook-points:end -->" %}

### 돌아갈 주소

화면이 Kratos 플로우를 만들 때 붙이는 `return_to`는 Kratos의 `selfservice.allowed_return_urls`에 있는 주소만 받습니다. `deploy/kratos/kratos.yml`은 이 값을 정하지 않으므로, 쓰려면 `kratos.env`에 화면과 애플리케이션의 주소를 쉼표로 구분해 넣습니다. 목록에 없는 주소는 Kratos가 400 `self_service_flow_return_to_forbidden`으로 거부합니다.

```
SELFSERVICE_ALLOWED_RETURN_URLS=https://login.example.com/,https://app.example.com/
```

### TOTP 발급자 이름

인증 앱에 보이는 TOTP 발급자 이름은 `kratos.env`의 `SELFSERVICE_METHODS_TOTP_CONFIG_ISSUER`로 정합니다.

### 화면 주소

`KRATOS_LOGIN_UI_URL` 등 여섯 항목은 Kratos가 브라우저를 보낼 화면의 주소입니다. `KRATOS_LOGIN_UI_URL`은 Hydra가 인가 요청에서 브라우저를 보내는 로그인 화면의 주소(`urls.login`)로도 사용됩니다([로그인](../flow/login.md#인가-코드-flow)).

### config의 추가 설정

`config`는 `kratos.yml` 뒤에 읽는 추가 설정(`/config/kratos.json`)을 만듭니다. [고정된 설정](#고정된-설정)이 여기에 들어 있으며, `KRATOS_HOOK_URL`을 설정하면 Envoy 훅 리스너로 보내는 애플리케이션 훅도 훅 목록에 들어갑니다. Jsonnet은 base64로 들어가며, 아래 상자에서 원문을 확인할 수 있습니다.

아래는 `KRATOS_HOOK_URL`을 설정했을 때의 예시입니다(`KRATOS_GUEST_SCHEMA_ID=guest`). 훅 주소는 `KRATOS_HOOK_URL`과 관계없이 훅 리스너의 주소입니다.

{% include-markdown "../_generated/kratos-extra.md" %}

## Hydra

Hydra 설정 파일은 `deploy/hydra/hydra.yml`입니다. issuer는 `AUTH_PUBLIC_URL` 뒤에 `/`를 붙인 값입니다.

??? note "deploy/hydra/hydra.yml"
    ```yaml
    {% include "../../deploy/hydra/hydra.yml" %}
    ```

??? note "deploy/compose.yaml의 hydra-migrate, hydra, hydra-janitor"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:hydra:start" end="# docs:hydra:end" %}
    ```

### Hydra 추가 설정

`config`는 `hydra.yml` 뒤에 읽는 추가 설정(`/config/hydra.json`)을 만듭니다.

{% include-markdown "../_generated/hydra-extra.md" %}
