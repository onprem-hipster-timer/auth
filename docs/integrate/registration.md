# 클라이언트 등록

로그인하려는 앱과 외부 클라이언트는 Hydra에 OAuth 2.0 클라이언트로 등록합니다. 토큰을 요청할 때 자신을 증명하는 방법에 따라 두 가지로 등록합니다.

| 방법 | 등록 대상 | 토큰 요청에 내는 증명 |
| --- | --- | --- |
| [PKCE](#pkce-클라이언트) | 비밀 값을 보관할 수 없는 클라이언트(네이티브 앱, 브라우저에서 실행되는 웹 앱) | 인가 요청 때 만든 `code_verifier` |
| [클라이언트 비밀 값](#비밀-값-클라이언트) | 서버에서 토큰을 요청하는 클라이언트 | 등록할 때 받은 `client_secret` |

`client_id`가 `https://` 주소인 클라이언트는 등록하지 않고 그 주소의 문서로 확인합니다([URL client_id](../features/client-id-metadata.md)).

등록 명령은 실행 중인 Hydra 컨테이너에서 실행합니다. 이 페이지의 `hydra` 명령은 아래 셸 함수이며, 명령을 실행할 셸에서 먼저 정의합니다. `DEPLOY`는 [설치](../start/install.md#1-배포-파일-복사)에서 정한 배포 디렉터리입니다.

=== "Compose"

    ```bash
    hydra() { docker compose -f "$DEPLOY/compose.yaml" exec hydra hydra "$@"; }
    ```

=== "Kubernetes"

    ```bash
    hydra() { kubectl exec deployment/auth -c hydra -- hydra "$@"; }
    ```

## PKCE 클라이언트

### 등록

`--token-endpoint-auth-method none`으로 등록합니다. 출력의 `client_id`를 앱에 설정합니다.

```bash
hydra create client -e http://127.0.0.1:4445 \
  --name "앱" \
  --grant-type authorization_code,refresh_token --response-type code \
  --scope openid,offline_access \
  --redirect-uri com.example.app:/oauth2/callback \
  --post-logout-callback com.example.app:/oauth2/logout \
  --audience app-api \
  --token-endpoint-auth-method none \
  --skip-consent --format json
```

### 연동

| 단계 | 앱이 보내는 값 |
| --- | --- |
| 인가 요청 | `code_challenge`(`code_verifier`의 SHA-256을 base64url로 인코딩한 값), `code_challenge_method=S256` |
| 토큰 요청 | `client_id`, `code`, `redirect_uri`, `code_verifier` |

```bash
curl -s "$AUTH/oauth2/token" \
  -d grant_type=authorization_code \
  -d client_id="$CLIENT_ID" \
  -d code="$CODE" \
  -d redirect_uri="$REDIRECT_URI" \
  -d code_verifier="$CODE_VERIFIER"
```

`code_challenge`가 없거나 `code_challenge_method`가 `plain`인 인가 요청은 거부됩니다. 사용자가 로그인을 마친 뒤 브라우저가 `redirect_uri`로 돌아올 때 `code` 대신 `error=invalid_request`가 붙습니다.

요청의 전체 순서는 [클라이언트 앱](client.md)에 있습니다.

## 비밀 값 클라이언트

### 등록

`--token-endpoint-auth-method client_secret_basic`으로 등록합니다. 출력의 `client_id`와 `client_secret`을 클라이언트의 서버에 설정합니다.

```bash
hydra create client -e http://127.0.0.1:4445 \
  --name "외부 클라이언트" \
  --grant-type authorization_code,refresh_token --response-type code \
  --scope openid,offline_access \
  --redirect-uri https://client.example.com/callback \
  --audience app-api \
  --token-endpoint-auth-method client_secret_basic --format json
```

!!! warning "client_secret"
    `client_secret`은 등록할 때 한 번만 출력되며 다시 조회할 수 없습니다. 브라우저나 앱에 넣지 않고 서버에만 보관합니다.

### 연동

| 단계 | 클라이언트가 보내는 값 |
| --- | --- |
| 인가 요청 | PKCE 값(`code_challenge`, `code_challenge_method=S256`). [URL client_id](../features/client-id-metadata.md)를 켠 auth에서는 필수이고, 끈 auth에서는 선택입니다 |
| 토큰 요청 | `Authorization` 헤더에 `client_id`와 `client_secret`(HTTP Basic), 본문에 `code`, `redirect_uri`. 인가 요청에 PKCE 값을 보냈으면 `code_verifier`도 보냅니다 |

```bash
curl -s "$AUTH/oauth2/token" \
  -u "$CLIENT_ID:$CLIENT_SECRET" \
  -d grant_type=authorization_code \
  -d code="$CODE" \
  -d redirect_uri="$REDIRECT_URI" \
  -d code_verifier="$CODE_VERIFIER"
```

토큰을 갱신할 때도 같은 방법으로 증명합니다.

```bash
curl -s "$AUTH/oauth2/token" \
  -u "$CLIENT_ID:$CLIENT_SECRET" \
  -d grant_type=refresh_token \
  -d refresh_token="$REFRESH_TOKEN"
```

`client_secret`을 헤더 대신 본문에 넣으려면 `--token-endpoint-auth-method client_secret_post`로 등록하고, 토큰 요청의 본문에 `client_id`와 `client_secret`을 넣습니다.

## 등록 옵션

| 옵션 | 값 |
| --- | --- |
| `--redirect-uri` | 인가 코드를 받을 주소. 네이티브 앱은 앱 전용 scheme의 주소를 지정합니다. 인가 요청의 `redirect_uri`와 글자 하나까지 같아야 합니다 |
| `--post-logout-callback` | 로그아웃을 마친 브라우저가 돌아올 주소. [로그아웃](../features/clients.md#로그아웃)의 `post_logout_redirect_uri`와 글자 하나까지 같아야 합니다 |
| `--scope` | 클라이언트가 요청할 수 있는 scope. 리프레시 토큰을 받으려면 `offline_access`가 필요합니다 |
| `--audience` | 클라이언트가 인가 요청의 `audience`나 `resource`로 요청할 수 있는 값. 애플리케이션 서버가 검증하는 값을 지정합니다 |
| `--token-endpoint-auth-method` | `none`(PKCE), `client_secret_basic`, `client_secret_post` |
| `--skip-consent` | [인가 화면](../features/consent.md#인가-화면) 없이 수락할 클라이언트에 지정합니다 |

## 조회, 변경, 삭제

```bash
hydra list clients -e http://127.0.0.1:4445
hydra get client <client_id> -e http://127.0.0.1:4445
hydra delete client <client_id> -e http://127.0.0.1:4445
```

`hydra update client <client_id>`는 클라이언트 전체를 새 값으로 바꿉니다. 지정하지 않은 옵션은 기본값이 되므로 등록할 때의 옵션을 모두 다시 지정합니다.

## 참조

| 자료 | 다루는 내용 |
| --- | --- |
| [hydra create client](https://www.ory.com/docs/hydra/cli/hydra-create-client) | 등록 명령의 옵션 |
| [Manage OAuth 2.0 and OpenID Connect clients](https://www.ory.com/docs/hydra/guides/oauth2-clients) | 클라이언트의 등록, 변경, 삭제 |
| [OAuth2 authorization code flow](https://www.ory.com/docs/oauth2-oidc/authorization-code-flow) | 인가 코드 Flow와 PKCE, 클라이언트 비밀 값을 쓰는 토큰 요청 |
| [OAuth2 refresh token grant](https://www.ory.com/docs/oauth2-oidc/refresh-token-grant) | 리프레시 토큰으로 하는 갱신 |
| [RFC 7636](https://www.rfc-editor.org/rfc/rfc7636) | PKCE |
| [RFC 8252](https://www.rfc-editor.org/rfc/rfc8252) | 네이티브 앱의 인가 요청과 `redirect_uri` |
