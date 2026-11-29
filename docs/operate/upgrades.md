# 버전 올리기

Envoy, Kratos, Hydra의 버전은 `integration/compose.yaml`의 이미지 태그가 기준입니다. 버전을 올리면 그 파일의 태그(Kratos·Hydra는 digest도)를 바꾸고 통합 테스트 두 벌을 돌립니다. 명령은 [검사 실행](../contribute/checks.md#통합-테스트)에 있습니다.

## Envoy

1. 새 이미지로 설정을 읽을 수 있는지 확인합니다.

    ```bash
    docker compose -p auth-skel -f integration/compose.yaml run --rm --no-deps envoy --mode validate -c /etc/envoy/envoy.json
    ```

2. 통합 테스트 `test`를 돌립니다. 경로 나누기와 정규화, Kratos로 가는 헤더, `Set-Cookie` 지우기, 리다이렉트, 본문 상한, 요청·응답 시간 상한, 요청 한도, policy 서비스가 멈췄을 때의 응답을 실제 Envoy로 확인합니다.
3. Envoy API의 Go 모듈(`github.com/envoyproxy/go-control-plane/envoy`)을 함께 올렸다면 Envoy 설정을 다시 만들고 바뀐 내용을 봅니다.

    ```bash
    go run ./cmd/envoyconfig deploy/envoy.json && git diff --exit-code deploy/envoy.json
    ```

## Kratos

policy 서비스가 기대는 Kratos의 동작은 다음과 같습니다. 새 버전에서 하나라도 바뀌면 policy 서비스 코드를 함께 고칩니다.

- 셀프서비스 제출 경로([상한과 응답](limits.md#검사-순서)의 경로 표)
- 제출 본문의 `method` 값(`password`, `profile`, `oidc`, `code`)과 식별자 자리(`identifier`, `password_identifier`, `traits.email`, `email`)
- `/sessions/whoami` 응답의 `identity.id`, `identity.schema_id`, `authentication_methods[].method`(메일 복구 코드 세션은 `code_recovery`)
- 로그인·가입 응답의 `session.identity.id`나 `identity.id`
- API 플로우 복구의 `continue_with`(`set_ory_session_token`, `show_settings_ui`)

올린 뒤에는 다음을 합니다.

1. `integration/kratos/kratos.yml`의 `version`을 이미지 버전과 맞춥니다.
2. 통합 테스트 `test-ory`를 돌립니다. 실제 Kratos로 가입, 로그인, 접근 기록, 비밀번호 변경 거절, 복구 코드로 비밀번호 바꾸기, `ui.action` 주소, 게스트 로그인과 이름 바꾸기, 경로 표기마다의 검사를 확인합니다.

## Hydra

1. 통합 테스트 `test-ory`를 돌립니다. `/.well-known/openid-configuration`의 `issuer`와 `jwks_uri`, 서명 키, 두 서버의 `/health/ready`와 404 응답을 Envoy를 거쳐 확인합니다.
2. Hydra 설정의 키 이름이 바뀌었으면 `integration/hydra/hydra.yml`을 고칩니다.
