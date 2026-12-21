# 게스트

게스트는 이메일 없이 만드는 임시 계정입니다. `GUEST_ENABLED`를 `true`로 설정하면 활성화되며, 다음 조건을 충족해야 합니다.

- 게스트 schema의 id는 `KRATOS_GUEST_SCHEMA_ID`의 값입니다(기본값 `guest`). 회원 schema의 id인 `default`는 지정할 수 없습니다.
- 게스트의 로그인 식별자(handle)는 `<게스트 id>@guest.invalid` 형식이어야 합니다. 게스트는 handle을 변경할 수 없습니다.
- 게스트 계정은 [관리 API](admin-api.md)로 생성합니다. 인증된 주소(`verifiable_addresses`)를 함께 지정해야 로그인할 수 있습니다.
- 게스트의 로그인 요청과 설정 변경 요청에는 Turnstile 토큰이 필요합니다([Turnstile](#turnstile)).

게스트 계정 생성 요청(`POST /identity/admin/identities`)의 본문은 다음과 같습니다. `<게스트 id>`는 50자 이하의 고유한 값이어야 하며(UUID 권장), 대소문자만 다른 값은 같은 것으로 취급됩니다. id에는 ASCII 문자만 사용할 수 있으며, ASCII가 아닌 문자가 포함된 id의 생성 요청과 수정 요청은 Kratos가 400으로 거부합니다.

```json
{
  "schema_id": "guest",
  "traits": {"handle": "<게스트 id>@guest.invalid", "name": "<이름>"},
  "credentials": {"password": {"config": {"password": "<비밀번호>"}}},
  "verifiable_addresses": [{"value": "<게스트 id>@guest.invalid", "via": "email", "verified": true}]
}
```

## 애플리케이션 훅

`KRATOS_HOOK_URL`과 `KRATOS_HOOK_AUDIENCE`를 설정하면 Kratos가 게스트 계정의 로그인 직후와 설정 변경 저장 전에 애플리케이션을 호출합니다. 애플리케이션이 거부하면 Kratos는 해당 요청을 거부합니다. 회원 계정에는 호출하지 않습니다.

| 시점 | 호출 주소 | 요청 본문 |
| --- | --- | --- |
| 게스트 로그인 직후 | `<KRATOS_HOOK_URL>/login` | `identity_id`, `schema_id` |
| 게스트 설정 변경 저장 전 | `<KRATOS_HOOK_URL>/settings/profile`, `/settings/password`, `/settings/oidc` | `identity_id`, `schema_id`, `traits` |

훅 요청은 Envoy의 훅 리스너(`127.0.0.1:8082`)를 거쳐 애플리케이션에 전달됩니다. 훅 리스너는 같은 네트워크 네임스페이스 안에서만 연결할 수 있습니다.

훅 리스너는 위 표의 경로로 온 POST 요청만 `KRATOS_HOOK_URL`의 호스트로 전달합니다. 그 밖의 요청에는 본문 없이 404로 응답합니다.

훅 리스너는 받은 `Authorization` 헤더를 지우고 auth가 발급한 액세스 토큰을 `Authorization: Bearer <토큰>`으로 넣습니다. `Host` 헤더는 `KRATOS_HOOK_URL`의 호스트로 바뀝니다.

### 훅 요청 확인

애플리케이션은 훅 요청의 토큰을 JWT로 검증합니다. 서명은 JWKS의 키로 확인하고, 다음 값이 일치해야 합니다.

| 값 | 설정 |
| --- | --- |
| 발급자(`iss`) | `AUTH_PUBLIC_URL` 뒤에 `/`를 붙인 값 |
| JWKS 주소 | `AUTH_PUBLIC_URL` 뒤에 `/.well-known/jwks.json`을 붙인 값. issuer의 OpenID Connect discovery 문서의 `jwks_uri`와 같습니다 |
| 대상(`aud`) | `KRATOS_HOOK_AUDIENCE` |
| 주체(`sub`) | `KRATOS_HOOK_CLIENT_ID`(기본값 `kratos-hook`) |

애플리케이션은 토큰이 없거나 서명, 발급자, 만료 시각이 올바르지 않으면 401, 대상이나 주체가 일치하지 않으면 403으로 응답합니다. 이 응답에는 아래 거부 형식의 본문이 없으므로 클라이언트는 [응답 형식 오류](#훅-응답-형식-오류)와 같은 응답을 받습니다.

`KRATOS_HOOK_AUDIENCE`에는 애플리케이션 API가 검증하는 audience와 다른 값을 지정합니다. 두 값이 다르면 훅 요청 토큰은 애플리케이션 API의 audience 검증을 통과하지 않고, 사용자의 액세스 토큰은 훅 요청 확인을 통과하지 않습니다.

토큰의 헤더는 `alg`가 `RS256`이고 `kid`가 JWKS의 키 하나를 가리킵니다. 내용은 다음과 같습니다(`AUTH_PUBLIC_URL=https://auth.example.com`, `KRATOS_HOOK_AUDIENCE=app-kratos-hook`).

```json
{
  "iss": "https://auth.example.com/",
  "aud": ["app-kratos-hook"],
  "sub": "kratos-hook",
  "client_id": "kratos-hook",
  "scp": [],
  "iat": 1796234872,
  "nbf": 1796234872,
  "exp": 1796235472,
  "jti": "786047de-139d-4a67-bc59-094972dbf2a8"
}
```

토큰의 유효 시간은 `ACCESS_TOKEN_TTL`(기본값 10분)입니다.

### 훅 요청 토큰

<!-- hook-token-flow:start -->
```mermaid
sequenceDiagram
    participant K as Kratos
    participant E as Envoy 훅 리스너
    participant T as hook-client
    participant H as Hydra
    participant A as 애플리케이션 훅
    K->>E: POST 훅 경로
    E->>T: 요청 헤더
    opt 받아 둔 토큰이 없거나 갱신 시점이 지남
        opt 이 프로세스의 첫 토큰 요청
            T->>H: 훅 클라이언트 삭제 후 등록(관리 API)
        end
        T->>H: POST /oauth2/token
        H-->>T: 액세스 토큰, 유효 시간
    end
    alt 쓸 토큰이 있음
        T-->>E: Authorization을 Bearer 토큰으로 교체
        E->>A: 훅 요청
        A-->>E: 응답
        E-->>K: 애플리케이션의 응답
    else 5초 안에 토큰을 받지 못함
        T-->>E: 401
        E-->>K: 401(애플리케이션을 호출하지 않음)
    end
```
<!-- hook-token-flow:end -->

훅 리스너는 훅 요청마다 `hook-client`(`127.0.0.1:9002`)에 요청 헤더를 보내 넣을 토큰을 받습니다. `hook-client`는 Hydra의 OAuth 2.0 클라이언트(`KRATOS_HOOK_CLIENT_ID`)로 client credentials grant를 요청해 토큰을 받습니다. 이 클라이언트는 `client_credentials`만 사용할 수 있고, `KRATOS_HOOK_AUDIENCE`만 대상으로 요청할 수 있습니다.

`hook-client`는 첫 훅 요청에서 이 클라이언트를 Hydra에 등록합니다. 같은 id의 클라이언트가 있으면 지우고 다시 등록합니다. 받은 토큰은 갱신 시점까지 다시 쓰고, 훅 요청이 없으면 Hydra를 호출하지 않습니다. 요청이 없는 동안 Hydra가 데이터베이스에 접속하지 않게 하기 위해서입니다.

클라이언트의 비밀 값은 `config`가 만들어 `hook-client` 볼륨의 `client.json`에 두고, 볼륨에 이미 있으면 그 값을 그대로 씁니다. `hook-client` 컨테이너만 이 볼륨을 읽으며, 비밀 값과 토큰은 로그에 남기지 않습니다. 애플리케이션에는 비밀 값을 설정하지 않습니다.

{% include-markdown "../_generated/hook-token.md" %}

Hydra에 연결할 수 없는 동안의 게스트 요청은 애플리케이션을 호출하지 않고 실패합니다. Hydra가 다시 응답하면 다음 훅 요청이 토큰을 받습니다.

### 응답

애플리케이션은 다음과 같이 응답해야 합니다.

| 결과 | 응답 |
| --- | --- |
| 허용 | 상태 200과 JSON 본문 `{}`, 또는 본문 없는 204 |
| 거부 | 상태 400, 403, 422 중 하나와 아래 형식의 JSON 본문 |

```json
{"messages": [{"instance_ptr": "#/", "messages": [{"id": 4000001, "text": "<사유>", "type": "error", "context": {}}]}]}
```

거부하면 Kratos는 로그인이나 설정 변경을 처리하지 않고, 클라이언트에 상태 400과 함께 위 메시지가 담긴 플로우를 반환합니다.

### 훅 응답 형식 오류

다음 경우에는 로그인이나 설정 변경이 처리되지 않습니다.

| 상황 | 클라이언트가 받는 응답 |
| --- | --- |
| 본문이 비어 있거나 JSON이 아닌 200, 위 형식의 본문이 없는 4xx | 400과 오류 본문(`error.code` 500) |
| 5xx 응답, 또는 애플리케이션에 연결할 수 없음 | Kratos가 같은 요청을 모두 세 번 보낸 뒤 400과 오류 본문(`error.code` 500). 오류 본문에 훅 리스너의 주소가 들어 있습니다 |
| 10초 안에 응답하지 않음 | Envoy가 Kratos에 504로 응답하고 Kratos가 다시 호출합니다. 클라이언트는 요청 15초 뒤 Envoy의 504를 받습니다 |
| `hook-client`가 토큰을 받지 못함 | 훅 리스너가 애플리케이션을 호출하지 않고 본문 없이 401로 응답합니다. 클라이언트는 400과 오류 본문(`error.code` 500)을 받습니다 |
| `hook-client`에 연결할 수 없음 | 훅 리스너가 애플리케이션을 호출하지 않고 500으로 응답합니다. Kratos는 위의 5xx 응답과 같이 처리합니다 |

## Turnstile

Turnstile 검증은 게스트 요청과 [2단계 인증](second-factor.md) 제출의 `X-Turnstile-Token` 헤더 값을 Turnstile siteverify로 검증합니다. `TURNSTILE_SECRET_KEY`를 설정했을 때 동작하며, 게스트 기능이나 2단계 인증을 켜려면 설정해야 합니다. 위젯의 `action`은 확인하지 않습니다. 한 번 사용된 토큰은 다시 사용할 수 없습니다. 사용된 토큰의 SHA-256 해시를 policy 서비스 프로세스의 메모리에 저장하며, 검증에 실패한 토큰도 사용된 것으로 처리합니다.

{% include-markdown "../_generated/turnstile.md" %}

`TURNSTILE_SECRET_KEY`가 Turnstile의 테스트용 비밀 키(항상 성공, 항상 실패, 이미 사용된 토큰)인 경우에는 토큰을 저장하지 않습니다.

### Turnstile siteverify 호출

확인할 요청이 있을 때만 호출합니다. `TURNSTILE_VERIFY_URL`로 `secret`(`TURNSTILE_SECRET_KEY`)과 `response`(토큰)를 폼 형식으로 POST합니다. policy 서비스에서 이 주소로 나가는 연결이 허용되어 있어야 합니다.
