# 의존성 갱신

Go 모듈, Compose 파일의 이미지, GitHub Actions는 Dependabot이 갱신합니다. 그 외의 항목은 직접 갱신해야 합니다. 어느 경우든 PR의 CI에서 [검사 실행](checks.md)의 모든 검사가 실행됩니다.

## Dependabot

`.github/dependabot.yml` 설정에 따라 매주 PR이 생성됩니다. 새 버전은 출시 후 일정 기간이 지난 뒤에 반영됩니다.

| 대상 | 범위 |
| --- | --- |
| Go 모듈 | `go.mod`의 모듈. `go` 지시문(Go 버전)은 갱신하지 않습니다 |
| Docker Compose | `deploy/compose.yaml`의 Envoy, Kratos, Hydra 이미지와 `integration/`의 golang, mailpit 이미지. 태그와 digest를 함께 갱신합니다. policy 이미지는 변수(`POLICY_IMAGE`)로 지정하므로 대상이 아닙니다 |
| GitHub Actions | 워크플로에서 사용하는 action |

## PR 확인 항목

- `github.com/envoyproxy/go-control-plane/envoy` 모듈이 갱신되면 생성되는 Envoy 설정이 달라질 수 있습니다. 생성 결과 비교 단계가 실패하면 `go run ./cmd/envoyconfig deploy/envoy.json`으로 다시 생성해 커밋하세요.
- Envoy 이미지가 갱신되면 `integration` 작업이 새 이미지로 `envoy --mode validate`와 `test`를 실행합니다.
- Kratos나 Hydra 이미지가 갱신되면 `integration` 작업의 `test-ory`가 새 이미지로 `deploy/`를 실행해 검증합니다. Kratos를 갱신할 때는 `deploy/kratos/kratos.yml`의 `version`도 이미지 버전에 맞춰 변경하세요.

policy 서비스는 Kratos의 다음 동작에 의존합니다. 릴리스 노트에 이와 관련된 변경이 있다면 policy 서비스 코드도 함께 수정해야 합니다.

- 셀프서비스 제출 경로([검사 순서](../operate/limits.md#검사-순서)의 경로 표)
- 요청 본문의 `method` 값(`password`, `profile`, `oidc`, `code`)과 식별자 필드(`identifier`, `password_identifier`, `traits.email`, `email`)
- `/sessions/whoami` 응답의 `identity.id`, `identity.schema_id`, `authentication_methods[].method`(복구 코드로 생성된 세션은 `code_recovery`)
- 로그인, 회원 가입 응답의 `session.identity.id` 또는 `identity.id`
- API 플로우 계정 복구 응답의 `continue_with`(`set_ory_session_token`, `show_settings_ui`)

## 수동 갱신 항목

### Go 버전

Go 버전을 올릴 때는 `go.mod`의 `go` 지시문과 `integration/compose.yaml`의 `golang` 이미지를 같은 버전으로 함께 변경합니다. CI는 `go.mod`에 지정된 버전의 Go를 설치하고, 통합 테스트는 `golang` 이미지에서 실행되기 때문입니다.

### CI에서 `go run`으로 실행하는 도구

golangci-lint, govulncheck, actionlint, ko의 버전은 `.github/workflows/ci.yml`의 `go run ...@<버전>`에 지정되어 있습니다. 갱신하려면 이 버전을 변경하세요.

### 문서 빌드 도구

pip-tools로 `requirements-docs.txt`를 다시 생성합니다. 가상 환경은 [문서](checks.md#문서) 빌드에 사용한 것을 그대로 사용합니다.

```bash
"$VENV/bin/pip" install pip-tools
"$VENV/bin/pip-compile" --upgrade requirements-docs.in
"$VENV/bin/mkdocs" build --strict
```
