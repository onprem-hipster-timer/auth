# 제출 본문

policy 서비스는 [셀프서비스 제출 경로](../flow/checks.md)로 오는 GET 이외 요청의 본문을 `method`가 정의한 필드와 값 형식으로 읽습니다. 읽을 수 없는 본문은 Kratos로 전달하지 않고 거부하며, 통과한 본문은 정의된 필드 이름으로 다시 만들어 전달합니다.

## 거부 조건

아래 조건에 해당하면 400 `invalid_request_body`로 응답합니다.

| 조건 | 예 |
| --- | --- |
| `method`가 없거나, 문자열이 아니거나, 그 경로에 정의된 값이 아님 | `{"identifier":"a@example.com"}`, 본문 없는 POST |
| `method`가 정의하지 않은 필드가 있음 | 로그인의 `{"method":"password","traits":{}}` |
| JSON 값의 형식이 정의와 다름 | `"identifier":123`, `"transient_payload":[1]` |
| JSON 값이 `null` | `"email":null` |
| 같은 필드가 두 번 있거나 대소문자만 다른 키가 함께 있음 | `{"method":"password","Method":"oidc"}`, 폼의 `method=a&method=b` |
| JSON 객체나 폼으로 해석할 수 없음 | UTF-8이 아닌 본문, 객체가 아닌 JSON |

설정 변경은 `method`가 없거나 정의된 값이 아니면 400 대신 403 `settings_require_email_recovery`로 응답합니다([검사 순서](../flow/checks.md)의 설정 변경 세션 단계).

값의 내용은 policy 서비스가 확인하지 않습니다. 필드가 빠졌거나, 값이 비었거나, 비밀번호가 맞지 않는 요청은 그대로 전달되고 Kratos가 플로우 본문으로 응답합니다.

## 필드 이름과 값

- 필드 이름은 대소문자를 구분하지 않고 인식합니다. `Identifier`로 보낸 값은 `identifier`로 전달됩니다.
- 값의 형식은 문자열, 불리언, 객체 세 가지입니다. [경로별 method와 필드](#경로별-method와-필드) 표에 표시가 없는 필드는 문자열입니다.
- 객체 필드(`traits`, `transient_payload`, `upstream_parameters`)는 객체인지만 확인하고 내용은 보낸 그대로 전달합니다. `traits`의 형식은 identity schema가 정합니다.

## 폼 본문

폼(`application/x-www-form-urlencoded`)의 값은 모두 문자로 전달됩니다. 불리언 필드도 보낸 문자 그대로 전달되며 Kratos가 해석합니다.

객체 필드는 점으로 이은 키로 보냅니다(`traits.email=a@example.com`). 객체 필드를 점 없이 보내거나, 객체가 아닌 필드에 점을 붙이면 거부합니다.

## 전달되는 본문

| 항목 | 전달 형태 |
| --- | --- |
| 필드 | 요청에 있던 필드만 전달합니다. 빈 문자열, `false`, `{}`도 그대로 전달합니다 |
| 필드 이름 | 표에 정의된 이름 |
| 순서 | 필드 이름 순 |
| JSON | 공백 없이 전달합니다. 객체 필드 안의 숫자 표기, `null`, 키 순서는 바뀌지 않습니다 |
| 폼 | 폼으로 전달합니다 |
| `Content-Length` | 다시 만든 본문의 길이 |

`method`가 `oidc`인 로그인, 회원 가입 요청은 `traits.email`을 뺀 본문으로 전달합니다.

## 경로별 method와 필드

Kratos API 명세가 경로마다 정의한 `method`와 필드입니다. Kratos 설정에서 활성화하지 않은 `method`의 요청은 Kratos가 거부합니다.

### 로그인

{% include-markdown "../_generated/submit-fields.md" start="<!-- submit-fields:login:start -->" end="<!-- submit-fields:login:end -->" %}

### 회원 가입

{% include-markdown "../_generated/submit-fields.md" start="<!-- submit-fields:registration:start -->" end="<!-- submit-fields:registration:end -->" %}

### 설정 변경

policy 서비스는 `password`와 게스트 세션의 `profile`만 전달합니다([검사 순서](../flow/checks.md)의 설정 변경 세션 단계).

{% include-markdown "../_generated/submit-fields.md" start="<!-- submit-fields:settings:start -->" end="<!-- submit-fields:settings:end -->" %}

### 이메일 인증

{% include-markdown "../_generated/submit-fields.md" start="<!-- submit-fields:verification:start -->" end="<!-- submit-fields:verification:end -->" %}

### 계정 복구

{% include-markdown "../_generated/submit-fields.md" start="<!-- submit-fields:recovery:start -->" end="<!-- submit-fields:recovery:end -->" %}

## method 활성화 후 확인

Kratos 설정에서 `method`를 새로 활성화해도 policy 서비스 설정은 바꾸지 않습니다. 활성화한 뒤 그 `method`의 요청이 400 `invalid_request_body`로 거부되면 policy 서비스의 [로그](logs.md#그-외의-로그)에서 거부된 필드 이름을 확인하세요. 화면이 보내는 필드가 위 표에 없는 경우입니다.
