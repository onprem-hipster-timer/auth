# 클라이언트와 토큰

로그인하려는 앱과 외부 클라이언트는 Hydra에 OAuth 2.0 클라이언트로 등록해야 합니다. 토큰은 Hydra가 발급하고, 애플리케이션 서버는 issuer의 JWKS로 검증합니다.

## 클라이언트 등록

등록하는 방법과 등록 옵션은 [클라이언트 등록](../integrate/registration.md)에 있습니다.

`CLIENT_ID_METADATA_ENABLED`를 켜면 `client_id`가 `https://` 주소인 클라이언트는 등록하지 않고 로그인할 수 있습니다([URL client_id](client-id-metadata.md)).

## 인가 요청과 토큰 요청

클라이언트는 다음 값으로 인가 요청 주소를 만듭니다. 전체 순서는 [로그인](../flow/login.md#인가-코드-flow)을 참고하세요.

| 매개변수 | 값 |
| --- | --- |
| `client_id` | 등록한 클라이언트의 id |
| `response_type` | `code` |
| `redirect_uri` | 등록한 주소 |
| `scope` | 등록한 scope 중 요청할 값(공백으로 구분) |
| `audience` | 등록한 audience 중 요청할 값 |
| `resource` | 등록한 audience 중 토큰을 사용할 서버의 값. `audience` 대신 보내거나 함께 보낼 수 있습니다([액세스 토큰의 audience](consent.md#액세스-토큰의-audience)) |
| `state` | 클라이언트가 생성한 임의의 값. 돌아온 값과 일치하는지 확인합니다 |
| `code_challenge`, `code_challenge_method` | PKCE 값과 `S256` |
| `prompt` | 선택. `login`이면 Hydra가 기억한 로그인을 쓰지 않고 로그인 화면을 엽니다 |

Hydra는 로그인한 브라우저를 기억합니다. `prompt` 없이 인가 요청을 보내면 기억한 계정으로 로그인 화면을 건너뛰거나, 다른 계정으로 로그인했을 때 로그인 화면을 한 번 더 엽니다. 매번 새로 로그인받으려는 클라이언트는 `prompt=login`을 보냅니다.

받은 `code`는 `POST /oauth2/token`에 `grant_type=authorization_code`, `code`, `redirect_uri`, `client_id`, `code_verifier`와 함께 제출합니다. 액세스 토큰이 만료되면 `grant_type=refresh_token`과 `refresh_token`으로 갱신합니다. 리프레시 토큰은 한 번만 사용할 수 있고, 갱신할 때마다 새로 발급됩니다. 구현 순서는 [클라이언트 앱](../integrate/client.md)을 참고하세요.

!!! warning "audience 지정"
    인가 요청에 `audience`와 `resource`를 모두 지정하지 않으면 액세스 토큰의 `aud`가 빈 배열입니다. `aud`를 검증하는 애플리케이션 서버는 이 토큰을 거부합니다.

## 인가 응답

Hydra가 클라이언트의 `redirect_uri`로 보내는 인가 응답에는 `iss`가 있습니다([RFC 9207](https://www.rfc-editor.org/rfc/rfc9207)). 성공 응답과 오류 응답에 모두 있습니다.

`iss`의 값은 issuer(`AUTH_PUBLIC_URL` 뒤에 `/`를 붙인 값)이며, discovery 문서의 `issuer`와 글자 하나까지 같습니다.

`iss`의 위치는 인가 요청의 `response_mode`에 따라 다릅니다. `code`, `state` 같은 다른 값과 같은 곳에 있습니다.

| `response_mode` | `iss`의 위치 |
| --- | --- |
| `query`(인가 코드의 기본값) | `redirect_uri`의 쿼리 문자열 끝 |
| `fragment` | 프래그먼트 끝 |
| `form_post` | 폼의 hidden 입력 |

discovery 문서는 `authorization_response_iss_parameter_supported`가 `true`입니다.

클라이언트는 받은 `iss`가 discovery 문서의 `issuer`와 같은지 확인한 뒤 `code`를 토큰 엔드포인트에 제출합니다. `issuer`는 `/`로 끝납니다.

## 토큰 클레임

액세스 토큰은 JWT(RS256)이며, ID 토큰에도 같은 계정 클레임이 들어갑니다.

| 클레임 | 값 |
| --- | --- |
| `iss` | `AUTH_PUBLIC_URL` 뒤에 `/`를 붙인 값 |
| `sub` | 계정의 identity id |
| `aud` | 인가 요청에 지정한 `audience`와 `resource`의 배열 |
| `client_id` | 토큰을 받은 클라이언트의 id |
| `scope` | 허용된 scope를 공백으로 이은 문자열([RFC 9068](https://www.rfc-editor.org/rfc/rfc9068)) |
| `scp` | 허용된 scope의 배열. `scope`와 같은 scope가 들어갑니다 |
| `schema_id` | 계정의 identity schema id(게스트는 `KRATOS_GUEST_SCHEMA_ID`) |
| `email`, `email_verified`, `name` | 계정 정보. `email`과 `name`은 계정에 값이 있을 때만 포함됩니다. 게스트 토큰에는 `email`이 없고 `email_verified`는 `false`입니다. [URL client_id](client-id-metadata.md) 클라이언트의 토큰에는 들어가지 않습니다 |
| `exp`, `iat`, `nbf`, `jti` | 만료 시각, 발급 시각, 토큰 id |
| `sid` | ID 토큰에만 들어가는 Hydra의 로그인 세션 id. 갱신한 ID 토큰에도 같은 값이 들어갑니다 |

URL client_id 클라이언트의 액세스 토큰에는 계정 클레임 중 `schema_id`만 들어갑니다. 리프레시 토큰으로 갱신한 액세스 토큰도 같습니다. 이 클라이언트가 `openid`를 요청해 받은 ID 토큰의 계정 클레임도 `schema_id`뿐입니다.

계정 클레임은 [인가 서비스](consent.md)가 인가 요청을 수락할 때와 토큰을 갱신할 때 Kratos의 계정 정보로 정합니다. 발급된 토큰의 값은 계정 정보가 바뀌어도 만료될 때까지 그대로이고, 다음 갱신에서 반영됩니다.

## 토큰 검증

애플리케이션 서버는 issuer(`AUTH_PUBLIC_URL` 뒤에 `/`를 붙인 값)와 검증할 `audience`만 설정하면 됩니다. 서명 검증에 필요한 공개 키는 issuer의 OpenID Connect discovery 문서(`/.well-known/openid-configuration`)가 가리키는 JWKS 주소에서 받고, 토큰 헤더의 `kid`로 키를 선택합니다.

## 유효 시간

| 대상 | 유효 시간 | 변경 방법 |
| --- | --- | --- |
| 액세스 토큰, ID 토큰 | 10분 | `ACCESS_TOKEN_TTL` |
| 리프레시 토큰 | 720시간. 갱신할 때마다 새로 계산됩니다 | `REFRESH_TOKEN_TTL` |
| 인가 코드 | 10분(Hydra 기본값) | `hydra.env`의 `TTL_AUTH_CODE` |
| Kratos 세션(로그인 화면의 쿠키) | 720시간 | `kratos.env`의 `SESSION_LIFESPAN` |

액세스 토큰은 JWT이므로 만료 전에 취소할 수 없습니다.

## 갱신 시 계정 확인

리프레시 토큰으로 갱신할 때마다 Hydra가 인가 서비스를 호출하고, 인가 서비스는 Kratos에서 계정을 조회합니다.

| 계정 상태 | 갱신 결과 |
| --- | --- |
| 유효한 계정 | 새 액세스 토큰과 ID 토큰에 조회 시점의 계정 클레임이 들어갑니다 |
| 삭제되었거나 비활성화된 계정(`state`가 `active`가 아님) | 403(`access_denied`). 토큰이 발급되지 않습니다 |
| Kratos에 연결할 수 없거나 2초 안에 응답이 없음 | Hydra가 세 번까지 다시 호출한 뒤 500(`server_error`). 리프레시 토큰은 사용되지 않은 상태로 남아 다시 제출할 수 있습니다 |

인가 요청에서도 같은 조건을 확인하며, 삭제되었거나 비활성화된 계정에는 토큰을 발급하지 않습니다([계정 확인](consent.md#계정-확인)).

삭제된 계정의 액세스 토큰은 `ACCESS_TOKEN_TTL`이 지날 때까지 서명 검증을 통과합니다.

[URL client_id](client-id-metadata.md) 클라이언트는 갱신할 때 클라이언트 정보 문서도 확인합니다. 정한 기간 안에 문서를 확인하지 못하면 갱신이 `invalid_client`로 거절되고 리프레시 토큰이 지워집니다([문서를 확인하지 못하는 클라이언트](client-id-metadata.md#문서를-확인하지-못하는-클라이언트)).

## 로그아웃

클라이언트는 리프레시 토큰을 `POST /oauth2/revoke`로 폐기하고, 브라우저를 Hydra의 로그아웃 엔드포인트로 보낸 뒤 보관한 토큰을 삭제합니다.

로그아웃 엔드포인트는 Hydra가 기억한 로그인과 로그인 화면의 Kratos 세션을 함께 끝냅니다. Kratos 로그아웃을 따로 부르지 않아도 됩니다.

`GET /oauth2/sessions/logout`에 다음 값을 붙여 브라우저를 이동시킵니다.

| 매개변수 | 값 |
| --- | --- |
| `id_token_hint` | 그 로그인에서 받은 ID 토큰(갱신으로 받은 것 포함). 만료된 토큰도 받습니다 |
| `post_logout_redirect_uri` | 클라이언트에 등록한 로그아웃 후 주소 중 하나 |
| `state` | 클라이언트가 생성한 임의의 값. 돌아온 값과 일치하는지 확인합니다 |

Hydra는 로그인 세션을 지운 뒤 브라우저를 `post_logout_redirect_uri`로 보내며, 주소에 `state`가 붙습니다. 등록한 클라이언트의 로그아웃에는 확인 화면이 없습니다.

[URL client_id](client-id-metadata.md) 클라이언트의 로그아웃은 사용자가 인가 화면에서 허용해야 진행됩니다([로그아웃 확인](consent.md#로그아웃-확인)). 허용하지 않으면 두 세션은 남고, 브라우저는 클라이언트로 돌아가지 않습니다.

URL client_id 클라이언트의 로그아웃 후 주소는 문서의 `post_logout_redirect_uris`에 적습니다([로그아웃 후 주소](client-id-metadata.md#로그아웃-후-주소)).

Kratos 세션은 Hydra가 로그아웃을 마칠 때 Kratos 관리 API로 끝냅니다. 이 호출은 브라우저 이동을 기다리게 하지 않으며, Kratos에 연결하지 못해도 로그아웃은 끝나고 Kratos 세션만 남습니다.

로그아웃은 발급된 토큰을 폐기하지 않습니다. 폐기하지 않은 리프레시 토큰은 로그아웃 뒤에도 갱신됩니다.

직접 등록한 클라이언트의 `post_logout_redirect_uri`는 등록할 때 `--post-logout-callback`으로 지정한 주소와 글자 하나까지 같아야 합니다([등록 옵션](../integrate/registration.md#등록-옵션)). 등록하지 않은 주소는 Hydra가 거부합니다.

`post_logout_redirect_uri`를 보내지 않으면 브라우저는 `AUTH_PUBLIC_URL` 뒤에 `/`를 붙인 주소로 돌아갑니다. 이때는 `state`도 보내지 않습니다.

`id_token_hint` 없이 로그아웃 엔드포인트로 이동하면 Hydra의 로그인 세션과 Kratos 세션은 남고, 인가 서비스가 400(`id_token_hint_required`)으로 응답합니다.

`sid` 클레임이 없는 `id_token_hint`는 Hydra가 거부하고 브라우저를 Hydra의 오류 주소로 보냅니다. 두 세션은 남습니다.
