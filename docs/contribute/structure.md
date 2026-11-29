# 저장소 구조

이 저장소는 Go 모듈 하나입니다. 실행 파일은 `cmd/` 아래 셋이고, 공통 코드는 `internal/` 아래 둘입니다. 패키지와 함수의 설명은 코드의 주석에 있습니다.

## 디렉터리

| 경로 | 내용 |
| --- | --- |
| `cmd/policy` | policy 서비스의 `main`. 환경 변수를 읽어 ext_proc gRPC 서버를 띄웁니다 |
| `cmd/envoyconfig` | Envoy 부트스트랩 설정을 만들어 `deploy/envoy.json`에 씁니다 |
| `cmd/docgen` | 문서 사이트의 값 표를 만들어 `docs/_generated/`에 씁니다 |
| `internal/layout` | 여러 실행 파일이 함께 쓰는 주소, 포트, 경로 접두사, 제출 경로, Envoy의 시간·본문 상한 |
| `internal/policy` | ext_proc 서버와 검사 규칙 |
| `deploy/` | 배포 템플릿. compose 파일, 값 예시(`env.example`), Kratos·Hydra 설정과 identity schema, `cmd/envoyconfig`가 만든 `envoy.json` |
| `integration/` | 통합 테스트. `compose.yaml`이 `deploy/compose.yaml`에 테스트 값(`test.env`)과 덧씌울 것(`compose.override.yaml`)을 얹어 띄웁니다 |
| `docs/`, `mkdocs.yml` | 이 문서 사이트 |
| `requirements-docs.in`, `requirements-docs.txt` | 문서 빌드 도구와 그 고정 버전 |
| `.github/workflows/ci.yml` | CI |
| `.github/dependabot.yml` | 의존성 자동 갱신 |

## 프로세스

| 프로세스 | 코드 | 역할 |
| --- | --- | --- |
| Envoy | `deploy/envoy.json` | 요청을 받아 policy 서비스에 묻고 Kratos나 Hydra로 넘깁니다 |
| policy 서비스 | `cmd/policy`, `internal/policy` | Kratos로 가는 요청을 검사하고, 메일 제출 뒤 메일 제출 훅을 부르고, 접근 기록을 남깁니다 |
| Kratos | `deploy/kratos/` | identity와 셀프서비스 플로우, 메일 보내기(courier) |
| Hydra | `deploy/hydra/` | OAuth 2.0, OpenID Connect |

요청이 지나는 길은 [구성과 요청 경로](../operate/architecture.md)에 있습니다.

## internal/policy의 파일

| 파일 | 내용 |
| --- | --- |
| `server.go` | ext_proc 스트림 처리. 요청 헤더·본문, 응답 헤더·본문 단계마다 할 일 |
| `check.go` | 검사 단계 `CheckSteps`와 거절 응답 |
| `headers.go` | Kratos로 넘기는 요청 헤더, 헤더 이름 설정 읽기 |
| `query.go` | 셀프서비스 제출 경로와 쿼리 문자열 검사 |
| `body.go` | 본문 표현 검사, 식별자 찾기와 맞추기 |
| `limit.go` | 요청 한도와 클라이언트 IP |
| `limit_store.go` | 요청 한도가 세는 값을 두는 저장소 `LimitStore`와 메모리 구현 |
| `session.go` | Kratos whoami와 설정 제출 검사 |
| `guest.go` | 게스트 handle 로그인, Turnstile 단계, 게스트 주소 검사 |
| `turnstile.go` | Turnstile siteverify 호출과 받은 토큰 기록 |
| `oidc.go` | 소셜 로그인 제출의 `traits.email` 빼기 |
| `mailhook.go` | 메일 제출 훅 요청 |
| `audit.go` | 접근 기록 |
| `env.go` | policy 서비스가 읽는 환경 변수와 그 값 읽기 |

테스트 파일은 같은 이름에 `_test.go`를 붙인 파일입니다(`server_test.go`, `body_test.go`, `query_test.go`, `limit_test.go`, `limit_store_test.go`, `session_test.go`, `guest_test.go`, `turnstile_test.go`, `oidc_test.go`, `mailhook_test.go`, `audit_test.go`, `headers_test.go`, `env_test.go`). 주제가 여럿인 파일의 테스트는 주제를 이름에 더한 파일로 나눕니다(`limit_process_test.go`, `limit_identifier_test.go`, `guest_address_test.go`, `guest_login_test.go`, `guest_settings_test.go`). `check.go`의 동작은 ext_proc 스트림으로 보는 다른 파일의 테스트가 확인합니다. 여러 파일이 함께 쓰는 테스트 도우미와 그 파일은 [테스트](rules.md#3-테스트)에 있습니다.

## 요청 한도 저장소

`SubmitLimiter`(`limit.go`)는 키와 한도를 정하고 결과를 응답으로 바꿉니다. 세는 값은 `limit_store.go`의 `LimitStore`에 둡니다.

```go
{% include "../../internal/policy/limit_store.go" start="// docs:limit-store:start" end="// docs:limit-store:end" %}
```

들어 있는 구현은 세는 값을 프로세스 메모리에 두는 `MemoryLimitStore` 하나입니다. 여러 프로세스가 함께 쓰는 저장소를 더할 때는 다음을 합니다.

1. `LimitStore`를 구현합니다. `Record`는 한 키의 세기와 판정을 한 번에 해서, 여러 프로세스가 같은 키로 함께 불러도 창 안에서 한도보다 많이 받지 않게 합니다. 저장소를 읽거나 쓸 수 없으면 오류를 돌려줍니다. policy 서비스는 그 요청을 Kratos로 넘기지 않고, [검사 순서](../operate/limits.md#검사-순서) 표에 적힌 요청 한도 단계의 응답으로 답하며 로그를 한 줄 남깁니다.
2. `limit_store_test.go`의 `testLimitStoreContract`를 부르는 테스트를 둡니다. 새 저장소와, 그 저장소가 보는 시각을 옮기는 함수를 넘깁니다(`TestMemoryLimitStoreContract`처럼). 같은 키로 함께 세는 경우도 보므로 `-race`로 돌립니다.
3. `cmd/policy/main.go`에서 `policy.NewSubmitLimiter`에 넘기는 저장소를 바꿉니다. 새 모듈을 쓰면 [허용한 import](checks.md#허용한-import)를 따릅니다.

## 코드 규칙

### 공통 값

주소, 포트, 경로 접두사, 제출 경로, Envoy의 상한처럼 둘 이상의 실행 파일이 쓰는 값은 `internal/layout`의 상수입니다. Envoy 설정, policy 서비스, 문서 표가 같은 상수를 읽습니다.

### 생성 파일

`deploy/envoy.json`과 `docs/_generated/`는 생성기가 만든 파일이라 손으로 고치지 않습니다. 바꾸려면 생성기나 그 생성기가 읽는 코드를 고치고, 아래 명령으로 다시 만들어 함께 커밋합니다. 그러지 않으면 `go test`(`cmd/envoyconfig/main_test.go`, `cmd/docgen/main_test.go`)와 CI의 생성 결과 비교 단계가 실패합니다.

```bash
go run ./cmd/envoyconfig deploy/envoy.json
go run ./cmd/docgen docs/_generated
```

### 입력 파싱

경로, 쿼리 문자열, 폼, 미디어 타입, JSON, IP 주소는 표준 라이브러리(`net/url`, `mime`, `encoding/json/v2`, `net/netip`)로, 헤더 이름은 `golang.org/x/net/http/httpguts`로 읽습니다. 직접 쪼개는 파서는 쓰지 않습니다.

### 오류 처리

응답 본문 닫기처럼 쓰지 않는 오류는 `_ =`로 버린다고 적습니다. golangci-lint가 확인하지 않은 오류를 찾습니다.

### 테스트 이름

`t.Run`의 이름은 상황과 결과를 담은 한국어 문장입니다. 예: `"2MB chunked 로그인 제출은 Kratos에 닿지 않고 Envoy가 413으로 답한다"`.
