# 애플리케이션 서버

애플리케이션 서버(API 서버)가 auth와 연동하는 지점은 토큰 검증과 게스트 계정 관리입니다.

| 연동 | 필수 여부 | 방향 |
| --- | --- | --- |
| [토큰 검증](#토큰-검증) | 필수 | 서버가 auth의 공개 키를 조회 |
| [게스트 계정 관리](#게스트-계정-관리) | 게스트 기능을 사용할 때 | 서버가 auth의 관리 API를 호출 |
| [애플리케이션 훅](#애플리케이션-훅) | 선택 | auth가 서버를 호출 |

## 토큰 검증

서버에는 두 값만 설정합니다.

| 값 | 내용 |
| --- | --- |
| issuer | `AUTH_PUBLIC_URL` 뒤에 `/`를 붙인 값 |
| audience | 클라이언트 등록의 `--audience`에 지정한 값 |

요청의 `Authorization: Bearer` 토큰을 다음 순서로 검증합니다. OpenID Connect discovery를 지원하는 JWT 라이브러리는 issuer와 audience만 지정하면 이 순서를 처리합니다.

1. `<issuer>.well-known/openid-configuration`의 `jwks_uri`에서 공개 키를 받아 보관합니다.
2. 토큰 헤더의 `kid`와 같은 키로 서명(RS256)을 확인합니다. 보관한 키에 그 `kid`가 없으면 공개 키를 다시 받습니다.
3. `iss`가 issuer와 같은지, `aud` 배열에 audience가 있는지, `exp`가 지나지 않았는지 확인합니다.

검증한 토큰에서 다음 클레임을 사용합니다([토큰 클레임](../features/clients.md#토큰-클레임)).

| 클레임 | 용도 |
| --- | --- |
| `sub` | 사용자 식별. Kratos의 identity id입니다 |
| `schema_id` | 회원과 게스트의 구분 |
| `email`, `email_verified`, `name` | 사용자 정보. 게스트 토큰에는 `email`이 없습니다 |
| `client_id`, `scope` | 토큰을 받은 클라이언트와 허용된 scope. 외부 클라이언트의 접근 범위를 제한할 때 사용합니다. `scope`는 공백으로 이은 문자열이고, 같은 scope가 `scp`에 배열로도 들어 있습니다 |

!!! warning "발급된 토큰의 유효 기간"
    액세스 토큰은 만료될 때까지(`ACCESS_TOKEN_TTL`, 기본 10분) 서명 검증을 통과하고, 클레임은 발급 시점의 계정 정보입니다. 계정을 삭제하거나 비활성화하면 그 계정의 토큰 갱신은 거부되지만([갱신 시 계정 확인](../features/clients.md#갱신-시-계정-확인)), 이미 발급된 액세스 토큰은 만료 전까지 유효합니다. 삭제한 계정의 요청을 그 전에 거부하려면 서버가 `sub`의 계정이 유효한지 직접 확인해야 합니다.

## 게스트 계정 관리

서버는 Kratos 관리 API의 허용된 요청으로 게스트 계정을 생성하고 삭제합니다. 접근 방법은 [관리 API](../features/admin-api.md)에서 설정합니다.

| 작업 | 요청 |
| --- | --- |
| 계정 생성 | `POST /identity/admin/identities` ([요청 본문](../features/guest.md)) |
| 계정 삭제 | `DELETE /identity/admin/identities/{id}` |
| 계정의 세션 만료 | `DELETE /identity/admin/identities/{id}/sessions` |
| 계정 목록 조회 | `GET /identity/admin/identities` |

게스트 로그인에서 서버가 맡는 순서는 다음과 같습니다([게스트 로그인](../flow/login.md#게스트-로그인)).

1. 로그인 화면의 요청을 받아 게스트 계정을 생성합니다. handle은 `<게스트 id>@guest.invalid` 형식이고, 비밀번호는 서버가 생성합니다.
2. handle과 비밀번호를 로그인 화면에 반환합니다.
3. 이후 요청에서 토큰의 `schema_id`가 게스트 schema의 id이면 게스트로 처리합니다. 응답으로 받은 identity id가 토큰의 `sub`입니다.

## 애플리케이션 훅

`KRATOS_HOOK_URL`을 설정하면 Kratos가 게스트의 로그인 직후와 설정 변경 저장 전에 서버를 호출하고, 서버는 그 요청을 허용하거나 거부할 수 있습니다. 요청과 응답 형식은 [애플리케이션 훅](../features/guest.md#애플리케이션-훅)을 참고하세요.

`https://` 주소의 훅을 받는 서버가 TLS 1.3과 X25519MLKEM768을 지원하면 Envoy는 X25519MLKEM768로 연결합니다([양자내성](../reference/post-quantum.md)).

훅 요청의 `Authorization: Bearer` 토큰은 [토큰 검증](#토큰-검증)과 같은 순서로 검증합니다. 서버에는 다음 값을 설정합니다.

| 값 | 내용 |
| --- | --- |
| issuer | `AUTH_PUBLIC_URL` 뒤에 `/`를 붙인 값 |
| audience | `KRATOS_HOOK_AUDIENCE`. 클라이언트 등록의 `--audience`와 다른 값입니다 |
| subject | `KRATOS_HOOK_CLIENT_ID`(기본값 `kratos-hook`) |

토큰의 `sub`가 subject와 같은지도 확인합니다. 토큰이 없거나 서명, 발급자, 만료 시각이 올바르지 않으면 401, 대상이나 주체가 일치하지 않으면 403으로 응답합니다([훅 요청 확인](../features/guest.md#훅-요청-확인)).

메일 발송 시점을 알아야 한다면 [메일 제출 훅](../features/mail.md#메일-제출-훅)을 사용합니다.
