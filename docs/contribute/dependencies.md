# 의존성 올리기

Go 모듈, compose 파일의 이미지, GitHub Actions는 Dependabot이 올리고, 나머지는 손으로 올립니다. 어느 쪽이든 PR의 CI가 [검사 실행](checks.md)의 검사를 모두 돌립니다.

## Dependabot

`.github/dependabot.yml`이 매주 PR을 엽니다. 새 버전은 정해진 기간이 지난 뒤에 올립니다.

| 대상 | 범위 |
| --- | --- |
| Go 모듈 | `go.mod`의 모듈. `go` 줄(Go 버전)은 올리지 않습니다 |
| Docker Compose | `deploy/compose.yaml`의 Envoy·Kratos·Hydra 이미지, `integration/`의 golang·mailpit 이미지. 태그와 digest를 함께 올립니다. policy 이미지는 변수(`POLICY_IMAGE`)라 대상이 아닙니다 |
| GitHub Actions | 워크플로의 action |

## PR에서 볼 것

- Go 모듈: `github.com/envoyproxy/go-control-plane/envoy`가 오르면 생성한 Envoy 설정이 달라질 수 있습니다. 비교 단계가 실패하면 `go run ./cmd/envoyconfig deploy/envoy.json`로 다시 만들어 커밋합니다.
- Envoy 이미지: `integration` 작업이 새 이미지로 `envoy --mode validate`와 `test`를 돌립니다.
- Kratos·Hydra 이미지: `integration` 작업의 `test-ory`가 템플릿을 새 이미지로 띄워 확인합니다. Kratos를 올리면 `deploy/kratos/kratos.yml`의 `version`도 이미지 버전으로 바꿉니다.

policy 서비스가 기대는 Kratos의 동작은 다음과 같습니다. 릴리스 노트에서 이 가운데 바뀐 것이 있으면 policy 서비스 코드를 함께 고칩니다.

- 셀프서비스 제출 경로([검사 순서](../operate/limits.md#검사-순서)의 경로 표)
- 제출 본문의 `method` 값(`password`, `profile`, `oidc`, `code`)과 식별자 자리(`identifier`, `password_identifier`, `traits.email`, `email`)
- `/sessions/whoami` 응답의 `identity.id`, `identity.schema_id`, `authentication_methods[].method`(메일 복구 코드 세션은 `code_recovery`)
- 로그인·가입 응답의 `session.identity.id`나 `identity.id`
- API 플로우 복구의 `continue_with`(`set_ory_session_token`, `show_settings_ui`)

## 손으로 올리는 것

### Go 버전

새 Go 버전을 쓸 때 `go.mod`의 `go` 줄과 `integration/compose.yaml`의 `golang` 이미지를 같은 버전으로 함께 바꿉니다. CI는 `go.mod`의 버전으로 Go를 설치하고, 통합 테스트는 `golang` 이미지로 돕니다.

### CI가 `go run`으로 부르는 도구

golangci-lint, govulncheck, actionlint, ko의 버전은 `.github/workflows/ci.yml`의 `go run ...@<버전>`에만 있습니다. 올리려면 그 버전을 바꿉니다. 문서는 그 단계를 파일에서 싣습니다.

### 문서 빌드 도구

`requirements-docs.txt`를 pip-tools로 다시 만듭니다. 가상 환경은 [문서](checks.md#문서) 빌드와 같은 것을 씁니다.

```bash
"$VENV/bin/pip" install pip-tools
"$VENV/bin/pip-compile" --upgrade requirements-docs.in
"$VENV/bin/mkdocs" build --strict
```
