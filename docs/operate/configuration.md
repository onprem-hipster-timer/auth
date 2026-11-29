# 설정

policy 서비스는 환경 변수로, Envoy는 이 저장소가 만든 설정 파일로, Kratos와 Hydra는 각자의 설정 파일로 설정합니다. 주소와 포트는 코드에 고정돼 있어 바꿀 수 없습니다([포트](architecture.md#포트)).

## policy 서비스의 환경 변수

{% include-markdown "../_generated/env.md" %}

게스트 규칙을 끄면 `KRATOS_GUEST_SCHEMA_ID`, `TURNSTILE_SECRET_KEY`, `TURNSTILE_VERIFY_URL`은 읽지 않습니다. 시작하지 못하면 이유를 한 줄 남기고 종료 코드 1로 끝납니다.

## Envoy 설정

Envoy는 `deploy/envoy.json` 하나로 돌고, 환경 변수나 배포마다 다른 값은 없습니다. 파일을 컨테이너에 넣고 `-c`로 넘깁니다. 만드는 방법은 [이미지와 Envoy 설정](build.md)에 있습니다.

## Kratos 설정

작동하는 설정은 저장소의 `integration/kratos/kratos.yml`입니다. 이 배치에서 Kratos 설정에 필요한 것은 다음과 같습니다.

### 공개 API 주소

`serve.public.host`와 `serve.public.port`는 [포트](architecture.md#포트) 표의 Kratos 공개 API 주소와 같아야 합니다. Envoy와 policy 서비스가 이 주소로 부릅니다.

### base_url

`serve.public.base_url`은 클라이언트가 보는 Envoy 주소에 `/identity/`를 붙인 값입니다. Kratos는 플로우의 `ui.action` 같은 주소를 이 값으로 만듭니다. 그래야 클라이언트가 그 주소로 Envoy를 거쳐 제출할 수 있습니다.

```yaml
serve:
  public:
    base_url: https://<바깥 주소>/identity/
```

### 관리 API

`serve.admin`은 Envoy가 넘기지 않습니다. policy 서비스도 관리 API를 부르지 않습니다. 어디서 닿는지는 [관리 API](running.md#관리-api)에 있습니다.

### 가입과 로그인

- 비밀번호 방식(`selfservice.methods.password`)은 Kratos 기본값으로 켜져 있습니다. `enabled: false`로 두면 가입·로그인 제출이 404로 끝납니다.
- 가입 뒤 세션을 만들려면 `session` 훅을 둡니다. 없으면 API 플로우 가입이 200으로 끝나도 세션 토큰이 오지 않습니다.

```yaml
selfservice:
  flows:
    registration:
      after:
        password:
          hooks:
            - hook: session
```

### 비밀번호 변경과 복구

policy 서비스는 GET 밖의 설정 제출 가운데 메일 복구 코드로 만든 세션의 비밀번호 변경만 넘깁니다. whoami 응답의 `authentication_methods` 마지막 방법이 `code_recovery`인 세션입니다. 그래서 복구는 코드 방식이어야 합니다.

```yaml
selfservice:
  methods:
    code:
      enabled: true
  flows:
    recovery:
      enabled: true
      use: code
```

API 플로우에서 복구 코드를 제출한 클라이언트가 세션 토큰과 설정 플로우를 받으려면 `continue_with`를 켭니다. 응답의 `continue_with`에 `set_ory_session_token`과 `show_settings_ui`가 옵니다. 끄면 API 플로우의 복구 코드 제출이 422로 끝나고 세션 토큰이 오지 않습니다.

```yaml
feature_flags:
  use_continue_with_transitions: true
```

### identity schema의 식별자

policy 서비스는 제출의 식별자를 정해진 자리에서 읽습니다. 로그인은 `identifier`(또는 `password_identifier`), 가입은 `traits.email`, 인증과 복구는 `email`입니다. 회원 schema는 `traits.email`을 비밀번호 식별자이자 인증·복구 주소로 둡니다(`integration/kratos/identity.schema.json`).

### 게스트 identity

게스트 규칙을 켜면 다음이 필요합니다.

- `identity.schemas`에 회원 schema(`identity.default_schema_id`)와 함께 게스트 schema가 있고, 그 id가 `KRATOS_GUEST_SCHEMA_ID`와 같아야 합니다. 게스트 schema가 없으면 관리 API로 게스트 identity를 만들 때 400(`Unable to find JSON Schema ID`)이 옵니다.
- 게스트의 로그인 식별자는 `<게스트 id>@guest.invalid` 꼴의 handle입니다. 저장소의 schema(`integration/kratos/guest.schema.json`)는 `traits.handle`을 비밀번호 식별자로 둡니다.
- policy 서비스는 게스트 identity를 만들지 않습니다. 게스트 identity는 Kratos 관리 API의 `/admin/identities`로 만듭니다.
- 게스트 세션의 설정 제출은 `method`가 `profile`일 때 넘깁니다.

### 메일

policy 서비스는 메일을 보내지 않습니다. 메일을 큐에 넣는 제출이 성공하면 `KRATOS_COURIER_JOB`의 Cloud Run 잡 실행만 요청합니다([로그와 바깥 호출](logs-and-outbound.md)).

Kratos는 인증·복구 메일을 큐에 넣기만 하고, 보내는 일은 Kratos courier(`kratos courier watch`나 `kratos serve --watch-courier`)가 `courier.smtp`로 합니다. `courier.smtp`가 없어도 Kratos는 시작하고 메일을 큐에 넣습니다. 통합 테스트는 courier를 돌리지 않고 큐의 메일을 관리 API(`/admin/courier/messages`)로 읽습니다.

### 비밀 값

통합 테스트 설정의 `secrets.default`, `secrets.cookie`, `secrets.cipher`는 저장소에 공개된 값입니다. 운영에서는 자기 값으로 바꿉니다.

## Hydra 설정

작동하는 설정은 저장소의 `integration/hydra/hydra.yml`입니다.

### 공개 API 주소

`serve.public.host`와 `serve.public.port`는 [포트](architecture.md#포트) 표의 Hydra 공개 API 주소와 같아야 합니다.

### issuer

`urls.self.issuer`는 클라이언트가 보는 Envoy의 루트 주소(`/`로 끝남)입니다. 그러면 `/.well-known/openid-configuration`의 `issuer`가 이 값이 되고, `jwks_uri`가 그 아래 `/.well-known/jwks.json`이 되어 Envoy를 거쳐 받을 수 있습니다.

```yaml
urls:
  self:
    issuer: https://<바깥 주소>/
```

`/identity/.well-known/openid-configuration`은 Kratos로 가서 404입니다.

`http` issuer는 Hydra를 `--dev`로 띄울 때만 받습니다([네 프로세스 띄우기](running.md#각-컨테이너의-실행)).

### 비밀 값

`secrets.system`이 있어야 합니다. 없으면 Hydra는 시작하지만 `/.well-known/openid-configuration`과 `/.well-known/jwks.json`이 500으로 끝납니다. 통합 테스트의 값은 공개된 값이므로 운영에서는 자기 값으로 바꿉니다.

### 관리 API

`serve.admin`은 Envoy가 넘기지 않습니다.
