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
- 게스트 계정은 [관리 API](architecture.md#관리-api-접근)로 생성합니다. 인증된 주소(`verifiable_addresses`)를 함께 지정해야 로그인할 수 있습니다.
- 게스트의 로그인 요청과 설정 변경 요청에는 Turnstile 토큰이 필요합니다([Turnstile](limits.md#turnstile)).

게스트 계정 생성 요청(`POST /identity/admin/identities`)의 본문은 다음과 같습니다. `<게스트 id>`는 50자 이하의 고유한 값이어야 하며(UUID 권장), 대소문자만 다른 값은 같은 것으로 취급됩니다. ASCII가 아닌 문자가 포함된 id로도 계정은 생성되지만 로그인이 400(`invalid_identifier`)으로 거부되므로 ASCII 문자만 사용하세요.

```json
{
  "schema_id": "guest",
  "traits": {"handle": "<게스트 id>@guest.invalid", "name": "<이름>"},
  "credentials": {"password": {"config": {"password": "<비밀번호>"}}},
  "verifiable_addresses": [{"value": "<게스트 id>@guest.invalid", "via": "email", "verified": true}]
}
```

### 애플리케이션 훅(선택)

`KRATOS_HOOK_URL`을 설정하면 Kratos가 게스트 계정의 로그인 직후와 설정 변경 저장 전에 애플리케이션을 호출합니다. 애플리케이션이 거부하면 Kratos는 해당 요청을 거부합니다. 회원 계정에는 호출하지 않습니다.

| 시점 | 호출 주소 | 요청 본문 |
| --- | --- | --- |
| 게스트 로그인 직후 | `<KRATOS_HOOK_URL>/login` | `identity_id`, `schema_id` |
| 게스트 설정 변경 저장 전 | `<KRATOS_HOOK_URL>/settings/profile`, `/settings/password`, `/settings/oidc` | `identity_id`, `schema_id`, `traits` |

훅 요청에는 `KRATOS_HOOK_AUTHORIZATION`의 값이 `Authorization` 헤더로 포함됩니다. 애플리케이션은 이 값으로 요청을 확인해야 합니다.

애플리케이션은 다음과 같이 응답해야 합니다.

| 결과 | 응답 |
| --- | --- |
| 허용 | 상태 200과 JSON 본문 `{}`, 또는 본문 없는 204 |
| 거부 | 상태 400, 403, 422 중 하나와 아래 형식의 JSON 본문 |

```json
{"messages": [{"instance_ptr": "#/", "messages": [{"id": 4000001, "text": "<사유>", "type": "error", "context": {}}]}]}
```

거부하면 Kratos는 로그인이나 설정 변경을 처리하지 않고, 클라이언트에 상태 400과 함께 위 메시지가 담긴 플로우를 반환합니다.

!!! warning "훅 응답 형식 오류"
    상태 200에 본문이 비어 있거나 JSON이 아닌 경우, 거부 응답에 위 형식의 본문이 없는 경우, 애플리케이션이 5xx로 응답하는 경우에는 로그인이나 설정 변경이 처리되지 않고 클라이언트가 상태 400과 오류 본문(`error.code`가 500)을 받습니다. 5xx의 경우 Kratos는 세 번까지 다시 호출하며, 오류 본문에 훅 주소가 포함됩니다.

### 메일

`KRATOS_SMTP_URI`의 형식은 SMTP 서버의 연결 방식에 따라 다릅니다.

| 연결 방식 | 형식 |
| --- | --- |
| TLS(465 포트) | `smtps://user:password@host:465/` |
| 암호화하지 않는 내부 SMTP 서버 | `smtp://host:25/?disable_starttls=true` |

메일 발송에 실패하면 Kratos의 로그에만 기록되며, 클라이언트 응답에는 나타나지 않습니다.

Kratos의 메일 발송 프로세스(courier)를 별도 프로세스로 분리해 필요할 때만 실행하는 환경이라면 `MAIL_SUBMIT_HOOK_URL`을 설정하세요. 메일 발송이 필요한 요청이 성공할 때마다 policy 서비스가 해당 URL을 호출합니다([외부 호출](logs-and-outbound.md#외부-호출)).

!!! note "인증 전 로그인의 메일"
    인증하지 않은 계정이 로그인을 시도할 때 Kratos가 보내는 인증 코드 메일에는 메일 제출 훅이 호출되지 않습니다.

## API 토큰(선택)

클라이언트가 Kratos 세션을 애플리케이션 서버에 제출할 JWT로 교환하는 기능입니다. `API_TOKEN_AUDIENCE`를 설정하면 활성화됩니다.

클라이언트는 세션 토큰으로 다음 요청을 보내고, 응답의 `tokenized` 값을 애플리케이션 서버에 `Authorization: Bearer` 헤더로 제출합니다.

```bash
curl -s -H "X-Session-Token: $SESSION_TOKEN" "$URL/identity/sessions/whoami?tokenize_as=api"
```

`ORIGIN_HEADER_NAME`을 설정했다면 `-H '<이름>: <값>'`을 추가해야 합니다.

| 클레임 | 값 |
| --- | --- |
| `iss` | `AUTH_PUBLIC_URL` 뒤에 `/`를 붙인 값(Hydra의 issuer와 동일) |
| `aud` | `API_TOKEN_AUDIENCE` |
| `sub` | 계정의 identity id |
| `schema_id` | 계정의 identity schema id(게스트는 `KRATOS_GUEST_SCHEMA_ID`) |
| `email`, `email_verified`, `name` | 계정 정보. `email`과 `name`은 계정에 값이 있을 때만 포함됩니다. 게스트 토큰에는 `email`이 없고 `email_verified`는 `false`입니다 |
| `exp` | 발급 시각에 `API_TOKEN_TTL`을 더한 값 |
| `iat`, `nbf`, `jti`, `sid` | 발급 시각, 토큰 id, 세션 id |

애플리케이션 서버는 issuer(`AUTH_PUBLIC_URL` 뒤에 `/`를 붙인 값)와 `API_TOKEN_AUDIENCE`만 설정하면 됩니다. 서명 검증에 필요한 공개 키는 issuer의 OpenID Connect discovery 문서(`/.well-known/openid-configuration`)가 가리키는 JWKS 주소에서 받습니다. 서명 알고리즘은 ES256입니다. JWKS에는 Hydra가 사용하는 다른 키도 함께 들어 있으므로 토큰 헤더의 `kid`로 키를 선택해야 합니다.

서명 키는 Hydra가 생성해 데이터베이스에 보관합니다. 처음 실행할 때 `hydra-keys`가 키를 생성하며, 운영자가 준비할 키 파일은 없습니다.

!!! warning "Hydra 중단 시 토큰 발급"
    Kratos는 서명 키를 Hydra에서 읽어 1시간 동안 보관합니다. 보관 중인 키가 없는 상태에서 Hydra에 연결할 수 없으면 토큰 발급 요청은 500(`tokenize_failed`)으로 실패합니다.

### 서명 키 교체

1. 새 키를 생성합니다. Hydra는 새 키와 기존 키의 공개 키를 즉시 함께 제공합니다.

    ```bash
    docker compose -f "$DEPLOY/compose.yaml" exec hydra hydra create jwk app.api-token --alg ES256 -e http://127.0.0.1:4445
    ```

2. 애플리케이션 서버가 새 공개 키를 받을 때까지 기다립니다. 공개 키를 보관하는 시간은 애플리케이션 서버의 설정을 따릅니다.
3. Kratos를 재시작합니다. 재시작한 뒤부터 새 키로 서명합니다.

    ```bash
    docker compose -f "$DEPLOY/compose.yaml" restart kratos
    ```

!!! warning "교체 순서"
    2단계를 건너뛰고 Kratos를 재시작하면, 기존 공개 키만 보관하고 있는 애플리케이션 서버가 새 키로 서명된 토큰을 거부합니다. Kratos를 재시작하지 않아도 1시간 안에 새 키로 서명하기 시작하므로, 키를 생성했다면 그 전에 2단계가 끝나야 합니다.

4. 기존 키로 서명된 토큰이 모두 만료된 뒤(`API_TOKEN_TTL` 경과 후) 기존 키를 삭제합니다. 첫 명령은 키 목록을 최신순으로 출력합니다. 맨 위의 키가 현재 서명에 사용되는 키이므로 나머지 키의 `kid`를 지정해 삭제합니다.

    ```bash
    docker compose -f "$DEPLOY/compose.yaml" exec hydra hydra get jwk app.api-token --public -e http://127.0.0.1:4445
    docker compose -f "$DEPLOY/compose.yaml" exec hydra sh -c "(printf 'DELETE /admin/keys/app.api-token/<kid> HTTP/1.1\r\nHost: 127.0.0.1:4445\r\nConnection: close\r\n\r\n'; sleep 2) | nc 127.0.0.1 4445"
    ```

    정상이라면 `HTTP/1.1 204 No Content`가 출력됩니다. 삭제한 키로 서명된 토큰은 더 이상 검증되지 않습니다.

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
