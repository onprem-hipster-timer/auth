# 저장소 구조

Go 모듈 하나로 구성된 저장소입니다. 실행 파일은 `cmd/` 아래에 세 개, 공용 패키지는 `internal/` 아래에 두 개 있습니다. 패키지와 함수에 대한 설명은 코드 주석을 참고하세요.

## 디렉터리

| 경로 | 내용 |
| --- | --- |
| `cmd/policy` | policy 서비스의 진입점. 환경 변수를 읽고 ext_proc gRPC 서버를 실행합니다 |
| `cmd/envoyconfig` | Envoy 설정 파일(`deploy/envoy.json`)을 생성합니다 |
| `cmd/docgen` | 문서에 들어가는 표(`docs/_generated/`)를 생성합니다 |
| `internal/layout` | 여러 실행 파일이 공유하는 주소, 포트, 경로, Envoy 제한 값 |
| `internal/policy` | ext_proc 서버와 검사 규칙 |
| `deploy/` | 배포 파일. Compose 파일, 환경 변수 예시(`env.example`), Kratos와 Hydra 설정, identity schema, Envoy 설정 |
| `integration/` | 통합 테스트. `deploy/compose.yaml`에 테스트용 값을 적용해 실행합니다 |
| `docs/`, `mkdocs.yml` | 문서 사이트 |
| `requirements-docs.in`, `requirements-docs.txt` | 문서 빌드 도구와 고정된 버전 |
| `.github/workflows/ci.yml` | CI |
| `.github/dependabot.yml` | 의존성 자동 갱신 |

## 프로세스

| 프로세스 | 관련 파일 | 역할 |
| --- | --- | --- |
| Envoy | `deploy/envoy.json` | 요청을 받아 policy 서비스의 검사를 거친 뒤 Kratos나 Hydra로 전달합니다 |
| policy 서비스 | `cmd/policy`, `internal/policy` | Kratos로 가는 요청을 검사하고, 메일 제출 훅을 호출하고, 접근 기록을 남깁니다 |
| Kratos | `deploy/kratos/` | 계정과 셀프서비스 플로우, 메일 발송 |
| Hydra | `deploy/hydra/` | OAuth 2.0, OpenID Connect |

요청이 처리되는 과정은 [구성과 요청 경로](../operate/architecture.md)를 참고하세요.

## 요청 제한 저장소

`SubmitLimiter`(`limit.go`)는 집계 키와 허용 횟수를 결정하고 결과를 응답으로 변환합니다. 집계 값의 저장은 `LimitStore`(`limit_store.go`) 인터페이스가 담당합니다.

```go
{% include "../../internal/policy/limit_store.go" start="// docs:limit-store:start" end="// docs:limit-store:end" %}
```

현재 구현은 프로세스 메모리에 저장하는 `MemoryLimitStore` 하나입니다. 여러 프로세스가 공유하는 저장소를 추가하려면 다음 순서로 진행합니다.

1. `LimitStore`를 구현합니다. `Record`는 집계와 허용 여부 판정을 원자적으로 처리해야 합니다. 여러 프로세스가 같은 키로 동시에 호출하더라도 허용 횟수를 초과해 허용해서는 안 됩니다. 저장소에 접근할 수 없으면 오류를 반환합니다. 이 경우 policy 서비스는 요청을 Kratos로 전달하지 않고 [검사 순서](../operate/limits.md#검사-순서) 표의 요청 제한 단계에 정의된 응답을 반환하며, 로그를 한 줄 남깁니다.
2. `limit_store_test.go`의 `testLimitStoreContract`를 호출하는 테스트를 작성합니다. 새 저장소와, 저장소가 기준으로 삼는 시각을 이동시키는 함수를 인자로 전달합니다(`TestMemoryLimitStoreContract` 참고). 동시 호출도 검증하므로 `-race` 옵션으로 실행하세요.
3. `cmd/policy/main.go`에서 `policy.NewSubmitLimiter`에 전달하는 저장소를 교체합니다. 새 모듈을 사용한다면 [허용된 import](checks.md#허용된-import)에 추가해야 합니다.
