# Hydra와 표준의 이름 차이

Hydra가 OAuth 2.0, OpenID Connect 표준과 다른 이름으로 받거나 내보내는 값과, 값마다 auth가 맞추는 범위입니다.

| 값 | 표준의 이름 | Hydra의 이름 | auth의 동작 |
| --- | --- | --- | --- |
| 액세스 토큰의 scope 클레임 | `scope`(공백으로 이은 문자열, [RFC 9068](https://www.rfc-editor.org/rfc/rfc9068) 2.2.3절) | `scp`(배열) | 두 클레임을 모두 넣습니다 |
| 리프레시 토큰을 요청하는 scope | `offline_access`([OpenID Connect Core 1.0](https://openid.net/specs/openid-connect-core-1_0.html) 11절) | `offline_access`, `offline` | 인가 화면에는 `offline_access`로만 알립니다 |
| 토큰을 쓸 리소스 서버 | `resource`([RFC 8707](https://www.rfc-editor.org/rfc/rfc8707)) | `audience` | 인가 요청의 두 파라미터를 모두 `aud`에 넣습니다 |
| 액세스 토큰 헤더의 `typ` | `at+jwt`(RFC 9068 2.1절) | `JWT` | 맞추지 않습니다 |

## scope 클레임

액세스 토큰에는 허용된 scope가 `scope`와 `scp`에 함께 들어갑니다. 두 클레임의 scope는 언제나 같고, 리프레시 토큰으로 갱신한 토큰도 같습니다.

```json
{
  "scope": "openid offline_access",
  "scp": ["openid", "offline_access"]
}
```

허용된 scope가 없는 토큰의 `scope`는 빈 문자열, `scp`는 빈 배열입니다.

## 리프레시 토큰 scope

Hydra는 허용된 scope에 `offline_access`나 `offline`이 있으면 리프레시 토큰을 발급합니다. 클라이언트는 `offline_access`를 요청합니다.

`offline`을 요청한 클라이언트에는 다음과 같이 동작합니다.

| 위치 | 이름 |
| --- | --- |
| 인가 화면이 받는 `requested_scope`([인가 요청](../features/consent.md#인가-화면)) | `offline_access` |
| 승인 목록의 `granted_scope`([승인 목록](../features/consent.md#목록)) | `offline_access` |
| 토큰 응답의 `scope`, 액세스 토큰의 `scope`와 `scp` | `offline` |
| 계정 접근 기록의 `scope`([로그](logs.md)) | `offline` |

discovery 문서의 `scopes_supported`에는 두 이름이 모두 있습니다.

## resource와 audience

인가 요청의 `resource`와 `audience`는 모두 액세스 토큰의 `aud`에 들어갑니다([액세스 토큰의 audience](../features/consent.md#액세스-토큰의-audience)).

토큰 요청의 `resource`는 반영되지 않습니다. 인가 코드와 리프레시 토큰으로 받는 토큰의 `aud`는 인가 때 정해진 값이고, client credentials 클라이언트는 토큰 요청의 `audience`로 지정합니다.

## 액세스 토큰 헤더의 typ

액세스 토큰 헤더의 `typ`은 `JWT`입니다. `typ`이 `at+jwt`인지 검사하는 JWT 라이브러리는 그 검사를 끄거나 `JWT`를 받도록 설정합니다.
