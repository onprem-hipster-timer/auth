# 메시지와 오류

## Kratos 메시지

Kratos가 플로우에 담는 메시지입니다. 화면은 `id`로 표시할 문구를 정하고, 정하지 않은 `id`는 Kratos의 문구를 표시합니다.

| `id` | 의미 | 오는 화면 |
| --- | --- | --- |
| 1010003 | 다시 로그인해야 함 | [로그인](login.md) |
| 1060001 | 본인 확인 완료. 새 비밀번호를 입력할 수 있음 | [설정 변경](settings.md) |
| 1060003 | 복구 코드를 보냄 | [계정 복구](recovery.md) |
| 1080002 | 이메일 인증 완료 | [이메일 인증](verification.md) |
| 1080003 | 인증 코드를 보냄 | [이메일 인증](verification.md) |
| 4000002 | 필요한 값이 비어 있음 | 모든 화면 |
| 4000005, 4000031, 4000032, 4000033, 4000034 | 쓸 수 없는 비밀번호(너무 짧음, 너무 김, 이메일과 비슷함, 유출된 적이 있음 등) | [회원 가입](registration.md), [설정 변경](settings.md) |
| 4000006 | 이메일 또는 비밀번호가 맞지 않음 | [로그인](login.md) |
| 4000007 | 이미 가입한 이메일 | [회원 가입](registration.md) |
| 4060006 | 복구 코드가 맞지 않거나 이미 사용함 | [계정 복구](recovery.md) |
| 4070006 | 인증 코드가 맞지 않거나 이미 사용함 | [이메일 인증](verification.md) |

```js
{% include "../../../examples/screens/auth.js" start="// docs:messages:start" end="// docs:messages:end" %}
```

## 오류 id

플로우 본문이 아닌 응답은 `error.id`로 구분합니다.

| `error.id` | 보내는 곳 | 의미 |
| --- | --- | --- |
| `invalid_identifier` | policy 서비스 | 이메일에 ASCII가 아닌 문자가 있음 |
| `address_not_accepted` | policy 서비스 | 인증이나 복구를 요청할 수 없는 주소 |
| `settings_require_email_recovery` | policy 서비스 | 계정 복구로 만든 세션이 아닌 세션의 비밀번호 변경 |
| `invalid_method`, `undefined_field`, `invalid_field_type`, `invalid_request_body` | policy 서비스 | 본문의 형식이 맞지 않음. 사용자의 입력으로는 발생하지 않으므로 화면의 요청 코드를 확인합니다([제출 본문](../../reference/submit-bodies.md#거부-조건)) |
| `session_already_available` | Kratos | 브라우저에 세션이 있음 |
| `session_inactive` | Kratos | 세션이 없음 |
| `security_csrf_violation` | Kratos | `csrf_token`이 맞지 않음. 화면을 새로 고치게 합니다 |
| `consent_forbidden`, `invalid_consent_challenge` | 승인 서비스 | [승인 화면](consent.md) |

```js
{% include "../../../examples/screens/auth.js" start="// docs:errors:start" end="// docs:errors:end" %}
```

## 참조

| 자료 | 다루는 내용 | 기준 |
| --- | --- | --- |
| [UI messages](https://www.ory.com/docs/kratos/concepts/ui-messages) | 메시지 id와 문구의 목록 | Ory 문서 최신판 |
| [Kratos 메시지 정의](https://github.com/ory/kratos/tree/v26.2.0/text) | 메시지 id와 문구의 원본 | Kratos v26.2.0 |
| [Kratos 오류 id 정의](https://github.com/ory/kratos/blob/v26.2.0/text/message_error.go) | `error.id`의 목록 | Kratos v26.2.0 |
