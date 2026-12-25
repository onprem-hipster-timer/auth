# 관리 API

게스트 계정을 생성하거나 계정을 삭제하는 애플리케이션 서버는 `/identity/admin/` 아래의 관리 API를 호출합니다. Envoy는 다음 요청만 `/identity`를 뗀 경로로 표의 전달 대상(Kratos 관리 API 또는 Hydra 관리 API)에 전달하고, `/identity/admin/` 아래의 다른 요청에는 본문 없이 404로 응답합니다. 아래 접근 방법을 설정하지 않았다면 `/identity/admin/` 아래의 모든 요청이 404입니다.

{% include-markdown "../_generated/admin.md" %}

접근 방법은 두 가지이며 기본적으로 모두 비활성화되어 있습니다. policy 서비스의 검사와 요청 제한은 적용되지 않습니다.

| 방법 | 설정 | 동작 |
| --- | --- | --- |
| 관리 리스너 | `AUTH_ADMIN_LISTEN` | 별도 포트를 지정한 주소에 엽니다 |
| 토큰으로 보호하는 관리 경로 | `ADMIN_JWT_ISSUER`, `ADMIN_JWT_JWKS_URI`, `ADMIN_JWT_AUDIENCE`, `ADMIN_JWT_SUBJECTS` | 공개 포트에서 지정한 발급자, 대상, 주체의 JWT가 있는 요청만 허용합니다 |

!!! danger "관리 리스너 주소"
    관리 리스너에는 인증이 없습니다. `AUTH_ADMIN_LISTEN`에는 애플리케이션 서버만 접근할 수 있는 내부 네트워크 주소를 지정해야 합니다.

토큰으로 보호하는 관리 경로에서 토큰이 없거나 서명, 발급자, 만료 시각이 올바르지 않으면 401, 대상이나 주체가 일치하지 않으면 403으로 응답합니다. 응답 본문은 `Jwt is missing`, `Jwt is expired`처럼 원인을 나타내는 일반 텍스트입니다. 앞단 프록시 확인을 설정했다면 이 경로에도 적용됩니다.

공개 포트의 관리 경로는 겹친 슬래시를 합친 경로로 확인하고, 퍼센트 인코딩된 슬래시나 역슬래시가 있는 경로에는 토큰과 상관없이 본문 없이 400으로 응답합니다([경로 구분](../flow/request.md#경로-구분)). 관리 리스너는 두 경우 모두 404로 응답합니다.

요청 본문이 1 MiB를 넘으면 Envoy가 413으로 응답하고 Kratos, Hydra로 전달하지 않습니다([본문 크기 제한](../reference/limits.md#envoy의-시간과-본문-크기-제한)).

계정 목록 조회의 다음 페이지 주소는 Kratos가 `/admin/identities?...` 형식의 경로로 반환합니다. 애플리케이션은 이 경로 앞에 `/identity`를 붙여 요청해야 합니다.

세션 만료 요청은 해당 계정에 세션이 없으면 Kratos가 404로 응답합니다.

## 계정 삭제 전 승인과 세션 정리

계정을 삭제하기 전에 그 계정의 identity id를 `subject`로 다음 순서로 요청합니다.

| 순서 | 요청 | 결과 |
| --- | --- | --- |
| 1 | `DELETE /identity/admin/oauth2/auth/sessions/consent?subject=<id>&all=true` | 모든 클라이언트에 준 승인과 그 승인으로 발급한 리프레시 토큰, 액세스 토큰을 철회합니다 |
| 2 | `DELETE /identity/admin/oauth2/auth/sessions/login?subject=<id>` | Hydra가 기억한 로그인을 지웁니다. 다음 인가 요청은 로그인 화면을 거칩니다 |
| 3 | `DELETE /identity/admin/identities/<id>` | 계정을 삭제합니다 |

`all=true` 대신 `client=<client_id>`를 보내면 그 클라이언트에 준 승인만 철회합니다. 1, 2번은 지울 것이 없어도 204로 응답합니다.

액세스 토큰은 JWT이므로, 리소스 서버가 서명으로만 확인하면 철회한 뒤에도 만료될 때까지 통과합니다([철회](consent.md#철회)).
