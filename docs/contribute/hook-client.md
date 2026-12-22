# hook-client

`hook-client`는 Kratos가 애플리케이션 훅을 부를 때 요청에 넣을 액세스 토큰을 Envoy 훅 리스너에 주는 서비스입니다. policy 서비스와 같은 이미지의 `hook-client` 명령으로 실행하며, `KRATOS_HOOK_URL`을 설정했을 때만 동작합니다. 운영자가 보는 동작은 [게스트의 훅 요청 토큰](../features/guest.md#훅-요청-토큰)에 있고, 이 페이지는 코드를 고치는 데 필요한 내용을 다룹니다.

## 훅 요청 Flow

{% include-markdown "../features/guest.md" start="<!-- hook-token-flow:start -->" end="<!-- hook-token-flow:end -->" %}

`hook-client`는 훅 요청이 왔을 때만 Hydra를 호출합니다. 시작할 때와 Envoy의 상태 확인에 답할 때는 호출하지 않습니다. Hydra를 호출하는 시점은 아래 테스트가 단언합니다.

## 코드 위치

서비스의 코드는 `internal/extproc/hooktoken`에 있습니다.

| 파일 | 내용 |
| --- | --- |
| `hooktoken.go` | `Tokens`. 받아 둔 토큰과 갱신 시점을 보관하고, 쓸 수 없으면 새로 받습니다. 동시에 온 호출을 한 번의 Hydra 요청으로 묶는 것(`turn`)과 등록 여부(`registered`)가 여기에 있습니다. 여기부터 읽습니다 |
| `hydra.go` | Hydra 호출. 클라이언트 등록(`register`), 토큰 요청(`request`), `invalid_client` 응답의 구분 |
| `server.go` | ext_proc gRPC 서버. 요청 헤더 메시지에 `Authorization`을 바꾸는 응답이나 401 응답을 보냅니다. gRPC 상태 확인도 이 서버가 답합니다 |
| `dto.go` | 훅 클라이언트 파일, 토큰 응답, 오류 응답에서 읽는 값 |

서비스 밖에서 함께 보아야 하는 곳입니다.

| 위치 | 내용 |
| --- | --- |
| `cmd/policy/hookclient.go` | `hook-client` 명령. 훅 클라이언트 파일을 읽어 서비스를 실행합니다. 파일이 비어 있으면(`KRATOS_HOOK_URL` 미설정) 서비스를 실행하지 않고 종료 신호를 기다립니다 |
| `internal/config/envoyconfig/hooklistener.go` | 훅 리스너. `hookAuthorization`이 `hook-client`에 묻는 ext_proc 필터이고, 404로 응답하는 경로에서는 필터를 끕니다 |
| `internal/config/envoyconfig/internal/cluster/cluster.go` | `HookClient`. `hook-client`로 가는 클러스터와 상태 확인 |
| `internal/config/envoyconfig/internal/httpfilter/health.go` | `/health/alive`와 `/health/ready`의 상태 조건. `KRATOS_HOOK_URL`을 설정하면 `hook-client`가 정상이어야 200입니다 |
| `internal/config/envoyconfig/hookclient.go` | `HookClientFile`. `config`가 쓰는 훅 클라이언트 파일의 내용 |
| `internal/config/layout/layout.go` | 주소와 포트(`HookClientHost`, `HookClientPort`), 제한 시간(`HookTokenTimeout`, `HookTokenMessageTimeout`), 갱신 시점(`HookTokenRenewBefore`), 파일 경로(`HookClientDir`, `HookClientFile`) |
| `deploy/compose.yaml`, `deploy/kubernetes/deployment.yaml` | `hook-client` 컨테이너 |

Envoy 쪽 설정과 서비스는 한 쌍입니다. Envoy는 요청 헤더만 보내고 응답과 본문은 보내지 않으므로, 서비스가 다른 메시지를 받게 하려면 `hookAuthorization`의 처리 방식도 함께 바꿔야 합니다. Envoy가 응답을 기다리는 시간(`HookTokenMessageTimeout`)은 서비스가 토큰을 기다리는 시간(`HookTokenTimeout`)보다 길어야 서비스의 401이 Envoy의 시간 초과보다 먼저 도착합니다.

## 응답별 원인

훅 리스너가 Kratos에 돌려주는 응답과 `hook-client` 컨테이너의 로그로 실패한 단계를 가릅니다.

| 훅 리스너의 응답 | 실패한 단계 | `hook-client` 로그 |
| --- | --- | --- |
| 401(본문 없음) | 서비스가 5초 안에 토큰을 받지 못함. 클라이언트 등록 실패, 토큰 요청 실패, 앞선 요청을 기다리다 시간 초과 | `훅 요청 토큰을 받지 못해 401로 응답함: <원인>` |
| 500 | Envoy가 `hook-client`에 연결하지 못함. 컨테이너가 없거나 서비스를 실행하지 않는 상태 | 없음. 시작할 때 `훅 클라이언트 파일이 비어 있어(KRATOS_HOOK_URL 미설정) hook-client를 실행하지 않음`을 남겼는지 확인합니다 |
| 504 | Envoy가 hook-client의 답을 기다리는 6초 또는 애플리케이션의 답을 기다리는 10초가 지남 | Envoy 접근 로그와 `layout.HookTokenMessageTimeout`, `layout.KratosHookResponseTimeout` 확인 |
| 애플리케이션의 401 | 토큰은 넣었으나 애플리케이션이 받아들이지 않음. `aud`(`KRATOS_HOOK_AUDIENCE`), 발급자, 서명 키를 확인합니다 | 없음 |

클라이언트를 등록할 때마다 `훅 클라이언트 <id>를 Hydra에 등록함`을 남깁니다. 프로세스마다 첫 훅 요청에서 한 번 남는 것이 정상이고, 그 뒤에 다시 남으면 Hydra가 토큰 요청에 `invalid_client`로 답해(Hydra의 데이터가 바뀜) 다시 등록한 것입니다. 비밀 값과 토큰은 어떤 로그에도 남기지 않습니다.

## 테스트

| 확인하는 것 | 위치 | 실행 |
| --- | --- | --- |
| 토큰 보관과 갱신, 동시 호출, 등록 순서, Hydra 실패와 `invalid_client` | `internal/extproc/hooktoken/hooktoken_internal_test.go`, `hooktoken_failure_internal_test.go` | `go test ./internal/extproc/hooktoken/` |
| ext_proc 응답(헤더 교체, 401), 상태 확인, 로그에 비밀 값과 토큰이 없음 | `internal/extproc/hooktoken/server_internal_test.go` | 위와 같음 |
| 훅 리스너의 필터와 클러스터, 훅 클라이언트 파일 | `internal/config/envoyconfig`의 `TestHookTokenService`, `TestHookListener`, `TestHookAuthorization`, `TestHookClientFile` | `go test ./internal/config/envoyconfig/` |
| 실제 Envoy로 확인한 호출 순서와 응답. 훅 요청 전에는 Hydra에 요청이 없음, 첫 훅에서 등록과 토큰, 재사용, 갱신, Hydra나 서비스가 멈췄을 때의 응답 | `integration/features_hook_token_test.go` | `test-features` |
| 실제 Hydra로 본 등록 시점, 토큰의 `exp`, 재사용과 갱신, 클라이언트가 지워진 뒤의 재등록 | `integration/hooks_token_ttl_test.go` | `test-features-ory-hook-token`(`ACCESS_TOKEN_TTL=6s`) |

통합 테스트의 실행 명령은 [검사 실행](checks.md#통합-테스트)에 있습니다.

단위 테스트는 `hydra_helpers_internal_test.go`의 테스트용 Hydra(`fakeHydra`)와 테스트가 옮기는 시계(`clock`)를 씁니다. `fakeHydra`는 받은 요청을 순서대로 기록하므로, Hydra를 호출하는 시점이나 횟수를 바꾸는 변경은 `h.take()`가 돌려주는 요청 목록을 단언하는 테스트로 확인합니다. 시간이 지나야 드러나는 동작은 `clock.advance`로 확인하고 `time.Sleep`으로 기다리지 않습니다.

`cmd/policy/hookclient.go`에는 단위 테스트가 없습니다. 통합 테스트도 서비스를 `hooktoken.New`와 `NewGRPCServer`로 직접 실행하므로 이 파일을 거치지 않습니다. 이 파일에는 파일 읽기와 수신 대기만 두고, Hydra를 호출하는 코드는 `internal/extproc/hooktoken`에 둡니다.

## 관련 파일

| 변경한 내용 | 함께 해야 하는 작업 |
| --- | --- |
| `layout.go`의 주소, 포트, 제한 시간, 갱신 시점 | `go run ./cmd/envoyconfig deploy/envoy.json`, `go run ./cmd/docgen docs/_generated` 실행 |
| 토큰을 요청하거나 갱신하는 시점, 실패했을 때의 응답 | `cmd/docgen`이 만드는 훅 요청 토큰 표(`docs/_generated/hook-token.md`)의 문장과 [게스트](../features/guest.md#훅-요청-토큰)의 설명 |
| 훅 클라이언트 파일의 형식 | `internal/config/envoyconfig/hookclient.go`의 `HookClientFile`과 `hooktoken.New`가 읽는 값(`dto.go`의 `hookClient`) |
| `hook-client` 컨테이너의 명령, 볼륨 | `deploy/compose.yaml`, `deploy/kubernetes/deployment.yaml`, [컨테이너와 이미지](../reference/containers.md) |
