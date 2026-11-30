# 의존성 갱신

Go 모듈, Compose 파일의 이미지, GitHub Actions는 Dependabot이 갱신합니다. 그 외의 항목은 직접 갱신해야 합니다.

## Dependabot

`.github/dependabot.yml` 설정에 따라 매주 PR이 생성됩니다.

| 대상 | 범위 |
| --- | --- |
| Go 모듈 | `go.mod`의 모듈. `go` 지시문(Go 버전)은 갱신하지 않습니다 |
| Docker Compose | `deploy/compose.yaml`의 Envoy, Kratos, Hydra 이미지와 `integration/`의 golang, mailpit 이미지. 태그와 digest를 함께 갱신합니다. policy 이미지는 변수(`POLICY_IMAGE`)로 지정하므로 대상이 아닙니다 |
| GitHub Actions | 워크플로에서 사용하는 action |

## PR 확인 항목

- `github.com/envoyproxy/go-control-plane/envoy` 모듈이 갱신되면 생성되는 Envoy 설정이 달라질 수 있습니다. 생성 결과 비교 단계가 실패하면 `go run ./cmd/envoyconfig deploy/envoy.json`으로 다시 생성해 커밋하세요.
- Envoy 이미지가 갱신되면 `integration` 작업이 새 이미지로 `envoy --mode validate`와 `test`를 실행합니다.
- Kratos나 Hydra 이미지가 갱신되면 `integration` 작업의 `test-ory`가 새 이미지로 `deploy/`를 실행해 검증합니다. Kratos를 갱신할 때는 `deploy/kratos/kratos.yml`의 `version`도 이미지 버전에 맞춰 변경하세요. [Kratos, Hydra API 타입](#kratos-hydra-api-타입)도 새 버전의 명세로 다시 생성하세요.

policy 서비스는 Kratos의 다음 동작에 의존합니다. 릴리스 노트에 이와 관련된 변경이 있다면 policy 서비스 코드도 함께 수정해야 합니다.

- 셀프서비스 제출 경로([검사 순서](../flow/checks.md)의 경로 표)
- 요청 본문의 `method` 값(`password`, `profile`, `oidc`, `code`)과 식별자 필드(`identifier`, `password_identifier`, `traits.email`, `email`)
- `/sessions/whoami` 응답의 `identity.id`, `identity.schema_id`, `authentication_methods[].method`(복구 코드로 생성된 세션은 `code_recovery`)
- 로그인, 회원 가입 응답의 `session.identity.id` 또는 `identity.id`
- API 플로우 계정 복구 응답의 `continue_with`(`set_ory_session_token`, `show_settings_ui`)
- `login_challenge`로 시작한 브라우저 플로우 로그인의 422 응답(`browser_location_change_required`, `redirect_browser_to`)과 그 응답의 세션 쿠키
- `oauth2_provider.url` 설정(Kratos가 Hydra의 로그인 요청을 수락하는 주소)

승인 서비스는 Hydra와 Kratos의 다음 동작에 의존합니다.

- Hydra 관리 API의 승인 요청 조회, 수락, 거부(`/admin/oauth2/auth/requests/consent`)와 응답의 `subject`, `skip`, `client.skip_consent`, `requested_scope`, `requested_access_token_audience`, `redirect_to`
- 승인 요청 수락의 `session.access_token`, `session.id_token`과 Hydra의 `oauth2.allowed_top_level_claims`
- Kratos 관리 API의 계정 조회 응답(`schema_id`, `traits`, `verifiable_addresses`)

## 수동 갱신 항목

### Go 버전

Go 버전을 올릴 때는 `go.mod`의 `go` 지시문과 `integration/compose.yaml`의 `golang` 이미지를 같은 버전으로 함께 변경합니다.

### CI에서 `go run`으로 실행하는 도구

golangci-lint, govulncheck, actionlint, ko의 버전은 `.github/workflows/ci.yml`의 `go run ...@<버전>`에 지정되어 있습니다. 갱신하려면 이 버전을 변경하세요.

### Kratos, Hydra API 타입

`internal/kratosapi`, `internal/hydraapi`의 타입은 `deploy/compose.yaml`에 고정한 Kratos, Hydra 버전의 OpenAPI 명세에서 생성합니다. 각 패키지의 `api.json`은 원본 명세에서 사용하는 스키마만 남기고 스키마의 `description`, `title`을 뺀 명세(`cmd/apispec`)이고, `*.gen.go`는 `api.json`에서 oapi-codegen으로 생성한 파일입니다. 두 파일 모두 직접 수정하지 않습니다. 원본 주소, 태그, 원본의 SHA-256, 다시 만드는 명령은 각 패키지의 `generate.go`에 있습니다.

Kratos나 Hydra 버전을 올릴 때는 다음 순서로 진행합니다.

1. 새 태그의 원본 명세를 내려받아 SHA-256을 계산합니다(`sha256sum`).
2. `generate.go`의 태그, 원본 주소, SHA-256을 새 값으로 바꿉니다.
3. `generate.go`에 적힌 명령으로 `api.json`을 다시 만들고 `go generate`로 타입을 생성합니다.
4. `git diff internal/kratosapi internal/hydraapi`로 타입 변경을 검토합니다. 필드 이름이나 타입이 바뀌었으면 그 타입을 사용하는 코드도 함께 수정합니다.
5. 실제 Kratos, Hydra로 [통합 테스트](checks.md#통합-테스트)(`test-ory`, `test-features-ory`)를 실행합니다.

새 스키마를 사용하려면 `generate.go`의 `-schemas`에 스키마 이름을 추가하고 같은 명령으로 다시 생성합니다. CI는 `go generate`로 다시 생성한 타입이 커밋된 파일과 같은지 확인합니다.

### 문서 빌드 도구

pip-tools로 `requirements-docs.txt`를 다시 생성합니다. 가상 환경은 [문서](checks.md#문서) 빌드에 사용한 것을 그대로 사용합니다.

```bash
"$VENV/bin/pip" install pip-tools
"$VENV/bin/pip-compile" --upgrade requirements-docs.in
"$VENV/bin/mkdocs" build --strict
```
