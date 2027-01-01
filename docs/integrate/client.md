# 클라이언트 앱

앱(웹, 네이티브)이 로그인해 토큰을 받고 애플리케이션 서버를 호출하기까지의 구현 순서입니다. 전체 순서도는 [로그인](../flow/login.md#인가-코드-flow)을 참고하세요.

## 준비 값

| 값 | 출처 |
| --- | --- |
| 인증 서버 주소 | 운영자가 설정한 `AUTH_PUBLIC_URL` |
| `client_id` | [클라이언트 등록](registration.md)의 출력 |
| `redirect_uri` | 등록한 주소. 네이티브 앱은 앱 전용 scheme, 웹 앱은 콜백 경로 |
| `post_logout_redirect_uri` | 등록한 로그아웃 후 주소 |
| `scope` | `openid offline_access` |
| `audience` | 애플리케이션 서버가 검증하는 값 |

엔드포인트 주소는 `<인증 서버 주소>/.well-known/openid-configuration`에서 확인할 수 있습니다(`authorization_endpoint`, `token_endpoint`, `revocation_endpoint`, `end_session_endpoint`).

## 1. 인가 요청

로그인을 시작할 때마다 임의의 값 두 개를 생성해 보관합니다.

| 값 | 생성 방법 |
| --- | --- |
| `code_verifier` | 43~128자의 임의 문자열 |
| `state` | 임의 문자열 |

`code_challenge`는 `code_verifier`의 SHA-256 해시를 패딩 없는 base64url로 인코딩한 값입니다. 다음 주소를 브라우저로 엽니다.

```text
<인증 서버 주소>/oauth2/auth
  ?client_id=<client_id>
  &response_type=code
  &redirect_uri=<redirect_uri>
  &scope=openid%20offline_access
  &audience=<audience>
  &state=<state>
  &code_challenge=<code_challenge>
  &code_challenge_method=S256
```

`audience` 대신 `resource`를 보내는 클라이언트는 `&resource=<값>`을 붙입니다. 값은 클라이언트에 등록한 audience와 글자 하나까지 같아야 합니다([액세스 토큰의 audience](../features/consent.md#액세스-토큰의-audience)).

이전 로그인과 관계없이 매번 로그인 화면을 열려면 `&prompt=login`을 붙입니다([인가 요청과 토큰 요청](../features/clients.md#인가-요청과-토큰-요청)).

| 앱 | 여는 방법 |
| --- | --- |
| 네이티브 | 앱 안 브라우저 탭. 열 수 없으면 시스템 브라우저 |
| 웹 | 현재 탭에서 이동 |

!!! warning "웹뷰 사용 금지"
    네이티브 앱에서 앱에 내장한 웹뷰로 열면 안 됩니다. 로그인 화면의 세션 쿠키가 시스템 브라우저와 공유되지 않습니다.

## 2. 콜백 수신

로그인과 인가가 끝나면 브라우저가 `redirect_uri`로 이동합니다.

| 결과 | 콜백 주소의 쿼리 |
| --- | --- |
| 성공 | `code`, `state`, `scope`, `iss` |
| 실패 | `error`, `error_description`, `state`, `iss` |

받은 `state`가 보관한 값과 다르면 처리를 중단합니다. 쿼리에서 읽은 `iss`가 discovery 문서의 `issuer`와 다를 때도 중단합니다([인가 응답](../features/clients.md#인가-응답)). 다음 경우에는 `error=access_denied`를 받습니다.

- 사용자가 인가 화면에서 거부함
- 인가 화면이 설정되지 않은 클라이언트임
- 계정이 삭제되었거나 비활성화됨

클라이언트에 등록되지 않은 `resource`를 보내면 `error=invalid_target`을 받습니다.

## 3. 토큰 요청

```bash
curl -s "$AUTH/oauth2/token" \
  -d grant_type=authorization_code \
  -d client_id="$CLIENT_ID" \
  -d redirect_uri="$REDIRECT_URI" \
  -d code="$CODE" \
  -d code_verifier="$CODE_VERIFIER"
```

```json
{"access_token": "<JWT>", "id_token": "<JWT>", "refresh_token": "<값>", "expires_in": 599, "scope": "openid offline_access", "token_type": "bearer"}
```

액세스 토큰과 리프레시 토큰은 플랫폼의 보안 저장소에 보관합니다.

## 4. 애플리케이션 서버 호출

액세스 토큰을 `Authorization: Bearer <access_token>` 헤더로 보냅니다. 토큰의 클레임은 [토큰 클레임](../features/clients.md#토큰-클레임)을 참고하세요.

## 5. 토큰 갱신

액세스 토큰이 만료되었거나 애플리케이션 서버가 401로 응답하면 리프레시 토큰으로 갱신합니다.

```bash
curl -s "$AUTH/oauth2/token" \
  -d grant_type=refresh_token \
  -d client_id="$CLIENT_ID" \
  -d refresh_token="$REFRESH_TOKEN"
```

응답은 토큰 요청과 같은 형식이며 리프레시 토큰도 새로 발급됩니다. 보관한 값을 새 리프레시 토큰으로 교체합니다. 갱신이 실패했을 때의 처리는 다음과 같습니다.

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| 400 `invalid_grant` | 리프레시 토큰이 만료되었거나 이미 사용됨 | 보관한 토큰을 삭제하고 1번부터 다시 시작합니다 |
| 403 `access_denied` | 계정이 삭제되었거나 비활성화됨 | 보관한 토큰을 삭제하고 로그인 전 상태로 돌아갑니다 |
| 500 `server_error` | 계정을 확인할 수 없음(일시적) | 보관한 리프레시 토큰으로 잠시 뒤 다시 시도합니다 |

!!! warning "리프레시 토큰의 일회 사용"
    리프레시 토큰은 한 번만 사용할 수 있습니다. 이미 사용한 리프레시 토큰을 다시 제출하면 400(`invalid_grant`)으로 거부되고, 그 토큰에서 갱신된 새 리프레시 토큰도 함께 무효가 됩니다. 앱은 갱신 요청을 동시에 여러 개 보내지 않아야 합니다.

## 6. 로그아웃

1. 리프레시 토큰을 폐기합니다.

    ```bash
    curl -s "$AUTH/oauth2/revoke" -d client_id="$CLIENT_ID" -d token="$REFRESH_TOKEN"
    ```

2. 브라우저를 Hydra의 로그아웃 엔드포인트로 보냅니다. 보관한 ID 토큰과, 등록한 로그아웃 후 주소, 새로 생성한 `state`를 붙입니다([로그아웃](../features/clients.md#로그아웃)).

    ```text
    <인증 서버 주소>/oauth2/sessions/logout
      ?id_token_hint=<ID 토큰>
      &post_logout_redirect_uri=<등록한 로그아웃 후 주소>
      &state=<state>
    ```

    브라우저가 `post_logout_redirect_uri`로 돌아오면 `state`가 보낸 값과 같은지 확인합니다.

3. 보관한 토큰을 삭제합니다.

로그인 화면의 Kratos 세션도 2번에서 함께 끝나므로 로그인 화면의 로그아웃 주소로 따로 보내지 않습니다.

## 게스트

게스트도 1~6번을 그대로 따릅니다. 앱은 게스트로 참여한다는 사실을 로그인 화면에 전달하기만 하면 되고, 게스트 계정 생성과 로그인 제출은 로그인 화면이 처리합니다([게스트 로그인](screens/login.md#게스트-로그인)). 받은 토큰이 게스트의 것인지는 `schema_id` 클레임으로 확인합니다.

## URL client_id

등록하지 않고 로그인하는 클라이언트(MCP 클라이언트 등)도 1~6번을 따릅니다. 운영자가 `CLIENT_ID_METADATA_ENABLED`를 설정했을 때만 쓸 수 있으며, discovery 문서의 `client_id_metadata_document_supported`로 확인합니다. 전체 순서도는 [URL client_id 클라이언트의 로그인](../flow/login.md#url-client_id-클라이언트의-로그인)을 참고하세요.

준비 값이 다음과 같이 다릅니다.

| 값 | 출처 |
| --- | --- |
| `client_id` | 클라이언트 정보 문서를 응답하는 `https://` 주소([클라이언트가 준비할 문서](../features/client-id-metadata.md#클라이언트가-준비할-문서)) |
| `redirect_uri` | 문서의 `redirect_uris`에 적은 주소. `127.0.0.1`과 `[::1]`의 `http` 주소, 문서에 포트 없이 적은 `localhost` 주소는 포트만 달라도 됩니다 |
| `scope` | 읽기 scope, 쓰기 scope, 선택 scope, `offline_access`, `openid` 중 필요한 것. discovery 문서의 `scopes_supported`에 있습니다 |
| `resource` | 토큰을 쓸 리소스 서버가 보호된 리소스 메타데이터로 공개하는 값 |

인가 요청은 `audience` 대신 `resource`를 보냅니다.

```text
<인증 서버 주소>/oauth2/auth
  ?client_id=https%3A%2F%2Fapp.example.com%2Foauth%2Fclient.json
  &response_type=code
  &redirect_uri=<redirect_uri>
  &scope=mcp%3Aread%20mcp%3Awrite%20offline_access
  &resource=<resource>
  &state=<state>
  &code_challenge=<code_challenge>
  &code_challenge_method=S256
```

```mermaid
flowchart LR
    doc["client_id 주소에<br/>문서 게시"] --> request["인가 요청<br/>(client_id, resource)"]
    request --> screen["사용자가 로그인하고<br/>인가 화면에서 허용"]
    screen --> code["redirect_uri로<br/>code, iss 수신"]
    code --> token["토큰 요청"]
    token --> call["리소스 서버 호출"]
```

| 받는 응답 | 의미 | 처리 |
| --- | --- | --- |
| 400 또는 503 `invalid_client`(브라우저에 직접 표시) | auth가 문서를 확인하지 못했습니다 | 문서의 주소와 내용을 확인합니다. 503은 잠시 뒤 다시 시도합니다 |
| Hydra의 오류 화면 `error=invalid_request` | `redirect_uri`가 문서의 주소와 맞지 않습니다 | 문서의 `redirect_uris`와 비교합니다. 문서에 포트를 적은 `localhost` 주소는 포트까지 같아야 합니다 |
| `redirect_uri`의 `error=invalid_target` | `resource`가 없거나 받지 않는 값입니다 | 리소스 서버가 공개하는 값을 그대로 보냅니다 |
| `redirect_uri`의 `error=invalid_scope` | 요청할 수 없는 scope가 있습니다 | `scopes_supported`에 있는 scope만 보냅니다 |
| `redirect_uri`의 `error=access_denied` | 사용자가 취소했거나, 연결할 수 없는 계정이거나, 줄 읽기, 쓰기, 선택 scope가 없습니다 | 읽기, 쓰기, 선택 scope를 하나 이상 요청했는지 확인합니다. 사용자에게 알리고 다시 시작하게 합니다 |

토큰 요청과 갱신에서는 5번의 표에 더해 다음 응답을 받을 수 있습니다([거절한 토큰 요청](../features/client-id-metadata.md#거절한-토큰-요청)).

| 응답 | 의미 | 처리 |
| --- | --- | --- |
| 400 또는 401 `invalid_client` | auth가 문서를 확인하지 못해 클라이언트를 지웠습니다 | `client_id` 주소의 문서를 고치고, 보관한 토큰을 삭제한 뒤 1번부터 다시 시작합니다 |
| 503 `temporarily_unavailable` | 클라이언트를 확인하지 못했습니다(일시적) | `Retry-After`의 시간이 지난 뒤 보관한 리프레시 토큰으로 다시 시도합니다 |

- `client_id` 주소의 문서는 로그인한 뒤에도 계속 게시합니다. 문서를 내리거나 문서의 `client_id`를 바꾸면 갱신이 거절됩니다([문서를 확인하지 못하는 클라이언트](../features/client-id-metadata.md#문서를-확인하지-못하는-클라이언트)).
- 사용자는 연결할 때마다 인가 화면을 봅니다. 쓰기 scope와 선택 scope는 사용자가 인가 화면에서 그 권한을 켰을 때만 허용되므로, 토큰 응답의 `scope`로 확인합니다.
- 리프레시 토큰은 `offline_access`를 요청했을 때만 받습니다.
- ID 토큰은 `openid`를 요청했을 때만 받습니다. 계정의 이메일 주소와 이름은 들어 있지 않습니다.
- 문서의 인증 방식이 `none`이면 토큰 요청과 갱신은 3번, 5번과 같습니다.
- 문서의 인증 방식이 `private_key_jwt`이면 토큰 요청, 갱신, 폐기에 `client_assertion_type`과 `client_assertion`을 더합니다([private_key_jwt 문서](../features/client-id-metadata.md#private_key_jwt-문서)).
- 로그아웃은 6번과 같습니다. `post_logout_redirect_uri`는 문서의 [`post_logout_redirect_uris`](../features/client-id-metadata.md#로그아웃-후-주소)에 있는 주소입니다. 사용자가 인가 화면에서 허용해야 로그아웃됩니다([로그아웃](../features/clients.md#로그아웃)).
