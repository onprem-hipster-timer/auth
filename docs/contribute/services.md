# 서비스 구성과 문제 추적

auth는 Envoy, policy 서비스, 인가 서비스, Kratos, Hydra와 선택 기능의 `hook-client`, Smokescreen으로 구성됩니다. 처음 기여한다면 이 페이지에서 담당 서비스를 찾고, [요청 경로](../flow/request.md)에서 전체 통신 구성을 확인한 뒤 [저장소 구조](structure.md)로 이동하세요.

## 실행 구성

같은 policy 이미지에서 다음 세 서비스를 별도 프로세스로 실행합니다. 컨테이너는 네트워크 네임스페이스 하나를 공유합니다.

`config` 명령은 이들의 실행 전에 설정 파일을 만들고 종료합니다.

| 서비스 | 실행 명령 | 요청을 보내는 쪽과 역할 | 구현 시작점 |
| --- | --- | --- | --- |
| policy 서비스 | `policy` | Envoy가 ext_proc로 요청 검사를 묻거나 응답 수정을 요청함 | `internal/extproc`, `internal/policy` |
| 인가 서비스 | `policy consent` | Envoy가 인가 요청을 전달하고 Hydra가 토큰 갱신 훅을 보냄 | `internal/consent/handler.go` |
| `hook-client` | `policy hook-client` | Envoy 훅 리스너가 애플리케이션 훅의 Authorization에 넣을 토큰을 요청함 | `internal/extproc/hooktoken`, `cmd/policy/hookclient.go` |

`KRATOS_HOOK_URL`을 설정해야 `hook-client`가 gRPC 요청을 받습니다. 설정하지 않으면 빈 클라이언트 파일을 읽고 종료 신호를 기다립니다.

Smokescreen은 별도 이미지의 프록시이며 `CLIENT_ID_METADATA_ENABLED`를 켰을 때 Envoy가 클라이언트 정보 문서와 `private_key_jwt` 클라이언트의 키를 가져오는 연결을 중계합니다.

이미지와 볼륨 구성은 [컨테이너와 이미지](../reference/containers.md)에 있습니다.

## 훅 요청 Flow

`config`가 `/hook-client/client.json`을 쓰고, `hook-client`가 시작할 때 읽습니다.

시작만으로 Hydra에 클라이언트를 등록하거나 토큰을 요청하지 않습니다. Kratos가 애플리케이션 훅을 호출할 때 다음 순서로 진행합니다.

{% include-markdown "../features/guest.md" start="<!-- hook-token-flow:start -->" end="<!-- hook-token-flow:end -->" %}

동시에 들어온 훅 요청은 토큰을 받는 호출을 기다립니다.

받은 토큰은 만료 30초 전까지 재사용하며, 유효 시간이 짧으면 절반이 지난 시점에 갱신합니다.

이미 등록한 클라이언트에 Hydra가 `invalid_client`로 답하면 한 번 다시 등록하고 토큰을 다시 요청합니다.

실패 응답, 파일별 역할과 테스트는 [hook-client](hook-client.md)에 있습니다.

## 상태 확인

상태 확인은 Envoy가 담당합니다. `/health/ready`가 200이면 `/health/alive`도 200인 상태입니다. `/health/alive`가 200이어도 데이터베이스에 연결할 수 없으면 `/health/ready`는 200이 아닙니다.

| 계기 | 호출 순서 | 확인하는 것 |
| --- | --- | --- |
| 주기적인 상태 검사 | Envoy → policy·hook-client의 gRPC 상태 확인, 인가 서비스·Kratos·Hydra의 `/health/alive`, Smokescreen의 TCP 연결 | 프로세스의 응답 여부. hook-client와 Smokescreen은 해당 기능을 켰을 때만 포함 |
| 클라이언트의 `/health/alive` 요청 | Envoy가 위 검사 결과로 직접 200 또는 503 응답 | 데이터베이스 준비 여부는 확인하지 않음 |
| 클라이언트의 `/health/ready` 요청 | Envoy의 공통 요청 제한 → 위 검사 결과 → 모두 정상이면 Kratos의 `/health/ready` → 200이면 Hydra의 `/health/ready` → 응답 반환 | 위 검사 결과와 Kratos·Hydra의 데이터베이스 연결, 마이그레이션 상태 |

`/health/ready`가 보는 검사 결과는 Envoy의 내부 리스너 `alive`가 답합니다. 이 리스너는 포트를 열지 않으며, 접근 로그도 남기지 않습니다.

`/health/ready`의 요청 제한, 대기 시간과 상태별 응답은 [상태 확인](../flow/request.md#상태-확인)에 있습니다.

## 관리 요청 Flow

공개 관리 경로에서는 Envoy가 관리 토큰을 검증한 뒤 관리 API로 전달합니다. JWKS는 토큰 검증에 필요할 때 가져와 10분 동안 보관합니다. 요청이 없으면 JWKS를 가져오지 않습니다.

```mermaid
flowchart TD
    request[공개 관리 경로 요청] --> cache{사용 가능한 JWKS 캐시}
    cache -->|있음| verify[토큰과 subject 확인]
    cache -->|없음| fetch[설정된 JWKS 주소로 요청]
    fetch -->|성공| verify
    fetch -->|실패| denied[401 응답]
    verify -->|허용| api[관리 API 전달]
    verify -->|거부| reject[거부 응답]
```

주소와 토큰 설정은 [관리 API](../features/admin-api.md)에 있습니다.

## 증상별 코드와 테스트

아래 경로는 저장소 루트 기준입니다. 먼저 [접근 로그](../reference/logs.md)에서 응답한 리스너와 upstream을 구분하세요.

`/health/alive`의 직접 응답은 접근 로그에 남지 않으며 `/health/ready`는 남습니다. `/health/ready`의 로그로 원인을 구분하는 방법은 [상태 확인 실패 원인](../flow/request.md#상태-확인-실패-원인)에 있습니다.

| 증상 또는 바꾸려는 동작 | 먼저 확인할 곳 | 수정할 코드 | 관련 테스트 |
| --- | --- | --- | --- |
| 로그인·설정 제출 검사 결과가 예상과 다름 | policy 서비스 로그와 검사 단계 | `internal/policy/check.go` | `internal/extproc/extproctest` |
| 클라이언트 승인이나 토큰 클레임이 예상과 다름 | 인가 서비스 응답과 계정 조회 결과 | `internal/consent/handler.go`, `internal/consent/service.go` | `internal/consent/handler_decide_test.go` |
| URL client_id의 문서 조회 실패 | policy 서비스 로그, 접근 로그의 `client_metadata` 줄, Smokescreen 로그, 문서 주소 | `internal/clientid/fetcher.go`, `internal/clientid/oauthflow`, `internal/config/envoyconfig/internal/outboundlistener/outboundlistener.go` | `internal/clientid`, `integration/features_clientid_listener_test.go` |
| `CLIENT_ID_METADATA_RESOLVER`를 설정했을 때 문서 주소의 이름 풀이 실패 | policy 서비스 로그, 접근 로그의 `doh` 줄 | `internal/clientid/smokescreen/resolver.go`, `internal/clientid/internal/doh/doh.go`, `internal/config/envoyconfig/internal/route/doh.go` | `internal/clientid/internal/doh`, `integration/features_clientid_resolver_test.go` |
| 훅이 애플리케이션에 도착하지 않고 401 | hook-client 로그의 등록·토큰 요청 실패 | `internal/extproc/hooktoken/hydra.go`, `internal/extproc/hooktoken/hooktoken.go` | `internal/extproc/hooktoken/hooktoken_failure_internal_test.go`, `integration/features_hook_token_test.go` |
| 훅 리스너가 500 또는 504 응답 | hook-client 실행 여부, 연결과 응답 제한 시간 | `cmd/policy/hookclient.go`, `internal/config/envoyconfig/hooklistener.go` | `integration/features_hook_token_test.go` |
| 토큰을 너무 자주 받거나 갱신하지 않음 | 토큰 재사용 시점과 `invalid_client` 재등록 로그 | `internal/extproc/hooktoken/hooktoken.go` | `internal/extproc/hooktoken/hooktoken_internal_test.go`, `integration/hooks_token_ttl_test.go` |
| `/health/alive`가 503 | 선택 서비스까지 포함해 각 프로세스가 응답하는지 | `internal/config/envoyconfig/internal/cluster/health.go`, `internal/config/envoyconfig/internal/cluster/cluster.go`, `internal/config/envoyconfig/internal/httpfilter/health.go` | `integration/health_test.go` |
| 상태 확인 응답의 본문이 예상과 다름 | 응답한 쪽이 Envoy인지 Hydra인지 | `internal/config/envoyconfig/internal/httpfilter/local_reply.go` | `internal/config/envoyconfig/envoyconfig_reply_test.go`, `integration/health_body_test.go` |
| `/health/ready`의 429·503·504 또는 호출 순서가 예상과 다름 | `/health/alive`의 상태, 위 상태 확인 순서와 `HEALTH_READY_TIMEOUT` | `internal/config/envoyconfig/internal/httpfilter/ready.go`, `internal/config/envoyconfig/alivelistener.go`, `internal/config/envoyconfig/internal/route/route.go`, `internal/config/envvar/ready.go` | `integration/ready_test.go`, `integration/ready_limit_test.go`, `integration/postquantum_ready_test.go` |
| 관리 토큰 요청 시 JWKS를 받지 못함 | `ADMIN_JWT_JWKS_URI`, Envoy 로그와 JWKS 제공 서버 | `internal/config/envoyconfig/internal/adminlistener/adminlistener.go` | `internal/config/envoyconfig/envoyconfig_jwks_test.go`, `integration/features_admin_test.go` |
| 배포 후에만 hook-client가 시작되지 않음 | 명령, `/hook-client` 볼륨, config가 쓴 파일 | `deploy/compose.yaml`, `deploy/kubernetes/deployment.yaml`, `cmd/policy/hookclient.go` | `cmd/policy/main_internal_hookclient_test.go`, `cmd/policy/main_internal_kubernetes_containers_test.go` |

Envoy 설정은 `internal/config/envoyconfig`에서 수정하고 `deploy/envoy.json`을 다시 생성합니다. 생성 명령과 통합 테스트 실행 구성은 [검사 실행](checks.md)에 있습니다.
