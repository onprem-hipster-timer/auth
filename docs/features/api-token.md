# API 토큰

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


## 서명 키 교체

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
