# 클라이언트와 토큰

로그인하려는 앱과 외부 클라이언트는 Hydra에 OAuth 2.0 클라이언트로 등록해야 합니다. 토큰은 Hydra가 발급하고, 애플리케이션 서버는 issuer의 JWKS로 검증합니다.

## 클라이언트 등록

실행 중인 Hydra 컨테이너에서 등록합니다. 출력의 `client_id`를 클라이언트에 설정합니다.

=== "직접 만든 앱"

    클라이언트 비밀 값이 없는 공개 클라이언트로 등록하고 PKCE를 사용합니다. `--skip-consent`를 지정하면 [승인 서비스](consent.md)가 승인 화면 없이 수락합니다.

    ```bash
    docker compose -f "$DEPLOY/compose.yaml" exec hydra hydra create client -e http://127.0.0.1:4445 \
      --name "앱" \
      --grant-type authorization_code,refresh_token --response-type code \
      --scope openid,offline_access \
      --redirect-uri com.example.app:/oauth2/callback \
      --audience app-api \
      --token-endpoint-auth-method none \
      --skip-consent --format json
    ```

=== "외부 클라이언트"

    사용자의 승인이 필요한 클라이언트입니다. 출력의 `client_secret`은 다시 조회할 수 없습니다.

    ```bash
    docker compose -f "$DEPLOY/compose.yaml" exec hydra hydra create client -e http://127.0.0.1:4445 \
      --name "외부 클라이언트" \
      --grant-type authorization_code,refresh_token --response-type code \
      --scope openid,offline_access \
      --redirect-uri https://client.example.com/callback \
      --audience app-api \
      --token-endpoint-auth-method client_secret_basic --format json
    ```

| 옵션 | 값 |
| --- | --- |
| `--redirect-uri` | 인가 코드를 받을 주소. 네이티브 앱은 앱 전용 scheme의 주소를 지정합니다 |
| `--scope` | 클라이언트가 요청할 수 있는 scope. 리프레시 토큰을 받으려면 `offline_access`가 필요합니다 |
| `--audience` | 클라이언트가 요청할 수 있는 `audience`. 애플리케이션 서버가 검증하는 값을 지정합니다 |
| `--skip-consent` | 승인 화면 없이 수락할 클라이언트에 지정합니다 |

## 인가 요청과 토큰 요청

클라이언트는 다음 값으로 인가 요청 주소를 만듭니다. 전체 순서는 [로그인](../flow/login.md#인가-코드-flow)을 참고하세요.

| 매개변수 | 값 |
| --- | --- |
| `client_id` | 등록한 클라이언트의 id |
| `response_type` | `code` |
| `redirect_uri` | 등록한 주소 |
| `scope` | 등록한 scope 중 요청할 값(공백으로 구분) |
| `audience` | 등록한 audience 중 요청할 값 |
| `state` | 클라이언트가 생성한 임의의 값. 돌아온 값과 일치하는지 확인합니다 |
| `code_challenge`, `code_challenge_method` | PKCE 값과 `S256` |

받은 `code`는 `POST /oauth2/token`에 `grant_type=authorization_code`, `code`, `redirect_uri`, `client_id`, `code_verifier`와 함께 제출합니다. 액세스 토큰이 만료되면 `grant_type=refresh_token`과 `refresh_token`으로 갱신합니다. 리프레시 토큰은 한 번만 사용할 수 있고, 갱신할 때마다 새로 발급됩니다. 구현 순서는 [클라이언트 앱](../integrate/client.md)을 참고하세요.

!!! warning "audience 지정"
    인가 요청에 `audience`를 지정하지 않으면 액세스 토큰의 `aud`가 빈 배열입니다. `aud`를 검증하는 애플리케이션 서버는 이 토큰을 거부합니다.

## 토큰 클레임

액세스 토큰은 JWT(RS256)이며, ID 토큰에도 같은 계정 클레임이 들어갑니다.

| 클레임 | 값 |
| --- | --- |
| `iss` | `AUTH_PUBLIC_URL` 뒤에 `/`를 붙인 값 |
| `sub` | 계정의 identity id |
| `aud` | 인가 요청에 지정한 `audience`의 배열 |
| `client_id` | 토큰을 받은 클라이언트의 id |
| `scp` | 허용된 scope의 배열 |
| `schema_id` | 계정의 identity schema id(게스트는 `KRATOS_GUEST_SCHEMA_ID`) |
| `email`, `email_verified`, `name` | 계정 정보. `email`과 `name`은 계정에 값이 있을 때만 포함됩니다. 게스트 토큰에는 `email`이 없고 `email_verified`는 `false`입니다 |
| `exp`, `iat`, `nbf`, `jti` | 만료 시각, 발급 시각, 토큰 id |

계정 클레임은 [승인 서비스](consent.md)가 승인 요청을 수락할 때와 토큰을 갱신할 때 Kratos의 계정 정보로 정합니다. 발급된 토큰의 값은 계정 정보가 바뀌어도 만료될 때까지 그대로이고, 다음 갱신에서 반영됩니다.

## 토큰 검증

애플리케이션 서버는 issuer(`AUTH_PUBLIC_URL` 뒤에 `/`를 붙인 값)와 검증할 `audience`만 설정하면 됩니다. 서명 검증에 필요한 공개 키는 issuer의 OpenID Connect discovery 문서(`/.well-known/openid-configuration`)가 가리키는 JWKS 주소에서 받고, 토큰 헤더의 `kid`로 키를 선택합니다.

## 유효 시간

| 대상 | 유효 시간 | 변경 방법 |
| --- | --- | --- |
| 액세스 토큰, ID 토큰 | 10분 | `ACCESS_TOKEN_TTL` |
| 리프레시 토큰 | 720시간. 갱신할 때마다 새로 계산됩니다 | `REFRESH_TOKEN_TTL` |
| 인가 코드 | 10분(Hydra 기본값) | `deploy/hydra/hydra.yml`의 `ttl.auth_code` |
| Kratos 세션(로그인 화면의 쿠키) | 720시간 | `deploy/kratos/kratos.yml`의 `session.lifespan` |

액세스 토큰은 JWT이므로 만료 전에 취소할 수 없습니다.

## 갱신 시 계정 확인

리프레시 토큰으로 갱신할 때마다 Hydra가 승인 서비스를 호출하고, 승인 서비스는 Kratos에서 계정을 조회합니다.

| 계정 상태 | 갱신 결과 |
| --- | --- |
| 유효한 계정 | 새 액세스 토큰과 ID 토큰에 조회 시점의 계정 클레임이 들어갑니다 |
| 삭제되었거나 비활성화된 계정(`state`가 `active`가 아님) | 403(`access_denied`). 토큰이 발급되지 않습니다 |
| Kratos에 연결할 수 없거나 2초 안에 응답이 없음 | Hydra가 세 번까지 다시 호출한 뒤 500(`server_error`). 리프레시 토큰은 사용되지 않은 상태로 남아 다시 제출할 수 있습니다 |

인가 요청에서도 같은 조건을 확인하며, 삭제되었거나 비활성화된 계정에는 토큰을 발급하지 않습니다([계정 확인](consent.md#계정-확인)).

삭제된 계정의 액세스 토큰은 `ACCESS_TOKEN_TTL`이 지날 때까지 서명 검증을 통과합니다.

## 로그아웃

클라이언트는 리프레시 토큰을 `POST /oauth2/revoke`로 폐기하고 보관한 토큰을 삭제합니다. 로그인 화면의 Kratos 세션은 `GET /identity/self-service/logout/browser`가 반환하는 `logout_url`로 이동해 종료합니다.

Hydra의 로그아웃 엔드포인트(`/oauth2/sessions/logout`)에 필요한 로그아웃 화면은 포함되어 있지 않습니다.
