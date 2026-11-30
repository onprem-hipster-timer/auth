# 게스트

게스트는 이메일 없이 만드는 임시 계정입니다. `GUEST_ENABLED`를 `true`로 설정하면 활성화되며, 다음 조건을 충족해야 합니다.

- 게스트 schema의 id가 `KRATOS_GUEST_SCHEMA_ID`와 일치해야 합니다. `deploy/kratos/`에 포함된 schema의 id와 변수의 기본값은 모두 `guest`입니다.
- 게스트의 로그인 식별자(handle)는 `<게스트 id>@guest.invalid` 형식이어야 합니다. 게스트는 handle을 변경할 수 없습니다.
- 게스트 계정은 [관리 API](admin-api.md)로 생성합니다. 인증된 주소(`verifiable_addresses`)를 함께 지정해야 로그인할 수 있습니다.
- 게스트의 로그인 요청과 설정 변경 요청에는 Turnstile 토큰이 필요합니다([Turnstile](#turnstile)).

게스트 계정 생성 요청(`POST /identity/admin/identities`)의 본문은 다음과 같습니다. `<게스트 id>`는 50자 이하의 고유한 값이어야 하며(UUID 권장), 대소문자만 다른 값은 같은 것으로 취급됩니다. ASCII가 아닌 문자가 포함된 id로도 계정은 생성되지만 로그인이 400(`invalid_identifier`)으로 거부되므로 ASCII 문자만 사용하세요.

```json
{
  "schema_id": "guest",
  "traits": {"handle": "<게스트 id>@guest.invalid", "name": "<이름>"},
  "credentials": {"password": {"config": {"password": "<비밀번호>"}}},
  "verifiable_addresses": [{"value": "<게스트 id>@guest.invalid", "via": "email", "verified": true}]
}
```

## 애플리케이션 훅

`KRATOS_HOOK_URL`을 설정하면 Kratos가 게스트 계정의 로그인 직후와 설정 변경 저장 전에 애플리케이션을 호출합니다. 애플리케이션이 거부하면 Kratos는 해당 요청을 거부합니다. 회원 계정에는 호출하지 않습니다.

| 시점 | 호출 주소 | 요청 본문 |
| --- | --- | --- |
| 게스트 로그인 직후 | `<KRATOS_HOOK_URL>/login` | `identity_id`, `schema_id` |
| 게스트 설정 변경 저장 전 | `<KRATOS_HOOK_URL>/settings/profile`, `/settings/password`, `/settings/oidc` | `identity_id`, `schema_id`, `traits` |

훅 요청에는 `KRATOS_HOOK_AUTHORIZATION`의 값이 `Authorization` 헤더로 포함됩니다. 애플리케이션은 이 값으로 요청을 확인해야 합니다.

애플리케이션은 다음과 같이 응답해야 합니다.

| 결과 | 응답 |
| --- | --- |
| 허용 | 상태 200과 JSON 본문 `{}`, 또는 본문 없는 204 |
| 거부 | 상태 400, 403, 422 중 하나와 아래 형식의 JSON 본문 |

```json
{"messages": [{"instance_ptr": "#/", "messages": [{"id": 4000001, "text": "<사유>", "type": "error", "context": {}}]}]}
```

거부하면 Kratos는 로그인이나 설정 변경을 처리하지 않고, 클라이언트에 상태 400과 함께 위 메시지가 담긴 플로우를 반환합니다.

!!! warning "훅 응답 형식 오류"
    상태 200에 본문이 비어 있거나 JSON이 아닌 경우, 거부 응답에 위 형식의 본문이 없는 경우, 애플리케이션이 5xx로 응답하는 경우에는 로그인이나 설정 변경이 처리되지 않고 클라이언트가 상태 400과 오류 본문(`error.code`가 500)을 받습니다. 5xx의 경우 Kratos는 세 번까지 다시 호출하며, 오류 본문에 훅 주소가 포함됩니다.

## Turnstile

Turnstile 검증은 게스트 기능(`GUEST_ENABLED`, 기본값 비활성화)을 활성화했을 때만 동작하는 선택 기능입니다. 게스트 요청의 `X-Turnstile-Token` 헤더 값을 Turnstile siteverify로 검증합니다. 한 번 사용된 토큰은 다시 사용할 수 없습니다. 사용된 토큰의 SHA-256 해시를 policy 서비스 프로세스의 메모리에 저장하며, 검증에 실패한 토큰도 사용된 것으로 처리합니다.

{% include-markdown "../_generated/turnstile.md" %}

`TURNSTILE_SECRET_KEY`가 Turnstile의 테스트용 비밀 키(항상 성공, 항상 실패, 이미 사용된 토큰)인 경우에는 토큰을 저장하지 않습니다.

### Turnstile siteverify 호출

게스트 기능을 활성화했을 때만 호출합니다. `TURNSTILE_VERIFY_URL`로 `secret`(`TURNSTILE_SECRET_KEY`)과 `response`(토큰)를 폼 형식으로 POST합니다. policy 서비스에서 이 주소로 나가는 연결이 허용되어 있어야 합니다.
