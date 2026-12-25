# 의존성 갱신

Go 모듈, Compose 파일의 이미지, GitHub Actions는 Dependabot이 갱신합니다. 그 외의 항목은 직접 갱신해야 합니다.

## Dependabot

`.github/dependabot.yml` 설정에 따라 매주 PR이 생성됩니다.

| 대상 | 범위 |
| --- | --- |
| Go 모듈 | `go.mod`의 모듈. `go` 지시문(Go 버전)은 갱신하지 않습니다 |
| Docker Compose | `deploy/compose.yaml`의 Envoy, Smokescreen, Kratos, Hydra 이미지, `integration/`의 golang, mailpit 이미지, `examples/screens/serve/compose.yaml`의 nginx 이미지. 태그와 digest를 함께 갱신합니다. policy 이미지는 변수(`POLICY_IMAGE`)로 지정하므로 대상이 아닙니다 |
| GitHub Actions | 워크플로에서 사용하는 action |

## PR 확인 항목

- `github.com/envoyproxy/go-control-plane/envoy` 모듈이 갱신되면 생성되는 Envoy 설정이 달라질 수 있습니다. 생성 결과 비교 단계가 실패하면 `go run ./cmd/envoyconfig deploy/envoy.json`으로 다시 생성해 커밋하세요.
- Envoy 이미지가 갱신되면 `envoy-config` 작업이 새 이미지로 `envoy --mode validate`를, `integration` 작업이 `test`를 실행합니다.
- Smokescreen 이미지가 갱신되면 `integration-features-ory` 작업의 `test-features-ory`가 `config`가 쓴 설정 파일로 새 이미지를 실행해 검증합니다. Smokescreen은 설정 파일에 모르는 키가 있으면 실행되지 않습니다.
- Kratos나 Hydra 이미지가 갱신되면 `integration-ory` 작업의 `test-ory`가 새 이미지로 `deploy/`를 실행해 검증합니다. Kratos를 갱신할 때는 `deploy/kratos/kratos.yml`의 `version`도 이미지 버전에 맞춰 변경하세요. [Kratos, Hydra API 타입](#kratos-hydra-api-타입)도 새 버전의 명세로 다시 생성하세요.

policy 서비스와 Envoy 설정은 Kratos의 다음 동작에 의존합니다. 릴리스 노트에 이와 관련된 변경이 있다면 policy 서비스 코드도 함께 수정해야 합니다.

- 셀프서비스 제출 경로([검사 순서](../flow/checks.md)의 경로 표)
- 제출 본문의 `method` 값과 `method`마다 정의된 필드 이름, 값 형식([제출 본문](../reference/submit-bodies.md)). API 명세에서 생성한 타입을 따르므로 [Kratos, Hydra API 타입](#kratos-hydra-api-타입)을 다시 생성하면 함께 바뀝니다
- 규칙이 읽는 `method` 값(`password`, `profile`, `oidc`)과 식별자 필드(`identifier`, `password_identifier`, `traits.email`, `traits.handle`, `email`)
- `/sessions/whoami` 응답의 `identity.id`, `identity.schema_id`, `authentication_methods[].method`(복구 코드로 생성된 세션은 `code_recovery`)
- API 플로우 계정 복구 응답의 `continue_with`(`set_ory_session_token`, `show_settings_ui`)
- 식별자를 저장하고 조회할 때의 정규화(앞뒤 공백 제거, 소문자 변환). 식별자별 요청 제한의 키가 같은 방식으로 정규화합니다
- 로그인, 회원 가입 성공을 알리는 info 수준 로그 줄과 그 줄의 `identity_id`, `session_id`, `http_request.headers.x-request-id`([로그](../reference/logs.md#로그인과-회원-가입))
- `oauth2_provider.url` 설정(Kratos가 Hydra의 로그인 요청을 수락하는 주소)

Envoy는 `internal/config/layout`에 적은 Hydra 공개 API 경로(`HydraAuthPath`, `DiscoveryPaths`, `HydraTokenPath`, `HydraPaths`)만 전달합니다. Hydra를 갱신할 때 이 경로가 바뀌었는지, discovery 문서에 새 엔드포인트 주소가 생겼는지 확인하세요. `test-ory`의 `TestEnvoyWithHydraDiscoveryAddresses`는 discovery 문서에서 이름이 `_endpoint`로 끝나는 필드나 `jwks_uri`에 전달하지 않는 주소가 있으면 실패합니다.

policy 서비스가 Hydra의 응답을 고치는 부분([Hydra 요청](../flow/request.md#hydra-요청))은 Hydra의 다음 동작에 의존합니다.

- 인가 엔드포인트가 클라이언트의 `redirect_uri`로 보내는 응답은 303이고, 로그인 화면, 인가 서비스, 오류 화면으로 보내는 응답은 302인 것
- `response_mode=form_post`의 인가 응답이 200 `text/html`이고 값이 `<form>` 안의 hidden 입력인 것
- discovery 문서(`/.well-known/openid-configuration`, `/.well-known/oauth-authorization-server`)가 압축하지 않은 JSON 객체인 것
- 인가 응답에 `iss`가 없고 discovery 문서에 `authorization_response_iss_parameter_supported`가 없는 것. Hydra가 이 값을 직접 넣으면 policy 서비스는 추가하지 않습니다
- discovery 문서에서 기기 인가와 credentials 엔드포인트를 알리는 필드의 이름(`internal/extproc/hydra.go`의 `removedDiscoveryFields`)

URL `client_id` 클라이언트의 주소 확인([인가 요청](../features/client-id-metadata.md#인가-요청))은 Hydra의 다음 동작에 의존합니다.

- 인가 요청의 `redirect_uri`를 등록한 주소와 글자 그대로 비교하고, `127.0.0.1`과 `[::1]`의 `http` 주소만 포트를 빼고 비교하는 것
- 로그인과 인가 뒤 브라우저를 다시 보내는 인가 요청 주소와 `request_url`에 처음 받은 인가 요청의 매개변수(`loopback_redirect_host` 포함)를 그대로 남기는 것
- 토큰 요청의 `redirect_uri`를 인가 요청의 `redirect_uri`와 글자 그대로 비교하는 것
- `post_logout_redirect_uris`의 스킴, 호스트, 포트가 `redirect_uris`의 주소 중 하나와 같지 않으면 클라이언트를 등록하지 않는 것

인가 서비스는 Hydra와 Kratos의 다음 동작에 의존합니다.

- Hydra 관리 API의 인가 요청 조회, 수락, 거부(`/admin/oauth2/auth/requests/consent`)와 응답의 `subject`, `skip`, `client.skip_consent`, `requested_scope`, `requested_access_token_audience`, `request_url`, `client.audience`, `redirect_to`
- 인가 요청 수락의 `session.access_token`, `session.id_token`과 Hydra의 `oauth2.allowed_top_level_claims`
- Hydra가 인가 요청의 `resource`를 처리하지 않고 `request_url`에 그대로 남기는 것, 수락의 `grant_access_token_audience`에 넣은 값이 인가 요청의 `audience`에 없어도 액세스 토큰의 `aud`에 들어가는 것
- Kratos 관리 API의 계정 조회 응답(`schema_id`, `traits`, `verifiable_addresses`)

## 수동 갱신 항목

### Go 버전

Go 버전을 올릴 때는 `go.mod`의 `go` 지시문과 저장소의 모든 `golang` 이미지(태그와 digest)를 같은 버전으로 함께 변경합니다.

### `go run`으로 실행하는 도구

golangci-lint, actionlint, kubeconform의 버전은 `.github/workflows/ci.yml`, govulncheck의 버전은 `.github/workflows/vulncheck.yml`, ko의 버전은 [policy 이미지](../reference/containers.md#policy-이미지)의 `go run ...@<버전>`과 `.github/workflows/image.yml`, `.github/workflows/trivy.yml`에 지정되어 있습니다. 갱신하려면 이 버전을 변경하세요.

golangci-lint의 버전은 [golangci-lint 설정](checks.md#golangci-lint-설정)의 `config verify` 명령에도 있으므로 함께 변경합니다.

### Kubernetes 스키마 버전

매니페스트를 검사하는 Kubernetes 버전은 `.github/workflows/ci.yml`의 `kubernetes` 작업에 있는 `-kubernetes-version`입니다. 세 단계의 값을 함께 변경합니다. 스키마가 있는 버전은 [kubernetes-json-schema](https://github.com/yannh/kubernetes-json-schema)의 `v<버전>-standalone-strict` 폴더로 확인합니다.

### Trivy

Trivy의 버전은 `.github/workflows/trivy.yml`의 `TRIVY_VERSION`에 있습니다. Dependabot은 Trivy를 설치하는 action만 갱신합니다.

### policy 이미지의 기본 이미지

기본 이미지의 digest는 `.ko.yaml`에 있고 Dependabot이 갱신하지 않습니다. ko 버전을 갱신할 때 함께 갱신합니다. 갱신한 뒤 이미지를 빌드하고, 이미지의 사용자가 [컨테이너와 이미지](../reference/containers.md)에 적은 값(`65532`)과 같은지 확인합니다.

```bash
docker image inspect ko.local/policy:latest --format '{{.Config.User}}'
```

### Kratos, Hydra API 타입

`internal/ory/kratosapi`, `internal/ory/hydraapi`의 타입은 `deploy/compose.yaml`에 고정한 Kratos, Hydra 버전의 OpenAPI 명세에서 생성합니다. 각 패키지의 `api.json`은 `cmd/apispec`으로 원본 명세에서 사용하는 스키마만 남기고 스키마의 `description`, `title`을 뺀 명세이고, `*.gen.go`는 `api.json`에서 oapi-codegen으로 생성한 파일입니다. 두 파일 모두 직접 수정하지 않습니다.

셀프서비스 제출 본문의 스키마(`-submit`으로 지정한 `update*FlowBody`의 `method`별 스키마)는 두 가지를 더 바꿉니다. 필수 표시(`required`)를 빼서 모든 필드를 없을 수 있는 값으로 생성하고, 하위 정의가 없는 객체 필드(`traits`, `transient_payload`, `upstream_parameters`)는 내용을 그대로 두는 타입(`jsontext.Value`)으로 생성합니다. 필수 여부와 객체의 내용은 Kratos가 확인합니다.

 원본 주소, 태그, 원본의 SHA-256, 다시 만드는 명령은 각 패키지의 `generate.go`에 있습니다.

Kratos나 Hydra 버전을 올릴 때는 다음 순서로 진행합니다.

1. 새 태그의 원본 명세를 내려받아 SHA-256을 계산합니다(`sha256sum`).
2. `generate.go`의 태그, 원본 주소, SHA-256을 새 값으로 바꿉니다.
3. `generate.go`에 적힌 명령으로 `api.json`을 다시 만들고 `go generate`로 타입을 생성합니다.
4. `git diff internal/ory`로 타입 변경을 검토합니다. 필드 이름이나 타입이 바뀌었으면 그 타입을 사용하는 코드도 함께 수정합니다. 제출 본문에 `method`가 추가되거나 빠졌으면 `internal/policy/internal/submission/methods.go`의 `submitBodyTypes`를 맞춥니다(`TestSubmitBodyTypesMatchSpec`이 차이를 알려 줍니다).
5. `go run ./cmd/docgen docs/_generated`로 [제출 본문](../reference/submit-bodies.md)의 표를 다시 생성합니다.
6. 실제 Kratos, Hydra로 [통합 테스트](checks.md#통합-테스트)(`test-ory`, `test-features-ory`)를 실행합니다.

새 스키마를 사용하려면 `generate.go`의 `-schemas`에 스키마 이름을 추가하고 같은 명령으로 다시 생성합니다. 제출 본문 스키마는 `-submit`에도 추가합니다. CI는 `go generate`로 다시 생성한 타입이 커밋된 파일과 같은지 확인합니다.

통합 테스트의 Kratos는 `password`, `code`, `profile`만 활성화합니다. 다른 `method`의 필드는 API 명세만 따르고 실제 Kratos로 확인하지 않습니다. 그 `method`를 활성화한 환경에서 화면이 보내는 필드가 명세에 없으면 요청이 거부되며, 거부된 필드 이름은 [로그](../reference/logs.md#제출-본문-거부)에 남습니다.

### 문서 빌드 도구

pip-tools로 `requirements-docs.txt`를 다시 생성합니다. 가상 환경은 [문서](checks.md#문서) 빌드에 사용한 것을 그대로 사용합니다.

```bash
"$VENV/bin/pip" install pip-tools
"$VENV/bin/pip-compile" --upgrade requirements-docs.in
"$VENV/bin/mkdocs" build --strict
```

Python 버전을 바꾸면 `ci.yml`과 `docs.yml`의 `python-version`을 함께 바꿉니다.
