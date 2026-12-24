# 컨테이너와 이미지

policy 이미지와 Smokescreen 이미지는 ko로 빌드합니다. 두 이미지의 기본 이미지는 `.ko.yaml`에 digest로 고정되어 있습니다.

두 이미지의 컨테이너는 사용자 `65532`로 실행됩니다.

## policy 이미지

policy 서비스 이미지는 `ghcr.io/onprem-hipster-timer/auth/policy`에 게시되어 있습니다. `.github/workflows/image.yml`이 main 브랜치의 커밋마다 ko로 빌드해 커밋 해시와 `latest` 태그로 게시합니다.

직접 빌드하려면 저장소 루트에서 다음 명령을 실행합니다.

```bash
go run github.com/google/ko@v0.19.1 build --local --base-import-paths ./cmd/policy
```

`--local` 옵션을 사용하면 이미지가 로컬 Docker에 `ko.local/policy:<digest>`와 `ko.local/policy:latest`로 등록됩니다.

새로 만든 Compose 볼륨에는 root만 쓸 수 있어 `deploy/compose.yaml`은 `config`를 root로 실행합니다.

`deploy/kubernetes`는 Pod의 `fsGroup`을 `65532`로 지정합니다. `fsGroup`은 볼륨에 붙는 그룹이며, `config`는 이 그룹 권한으로 볼륨에 쓰고 다른 컨테이너는 `config`가 쓴 파일을 이 그룹 권한으로 읽습니다. 컨테이너를 실행하는 사용자와는 별개의 값입니다.

이 이미지는 네 가지 용도로 실행됩니다.

| 명령 | 용도 |
| --- | --- |
| (기본) | policy 서비스. Envoy의 ext_proc 호출을 받습니다 |
| `consent` | 인가 서비스. Hydra의 인가 요청을 처리합니다 |
| `hook-client` | Envoy 훅 리스너가 훅 요청에 넣을 토큰을 줍니다. `/hook-client/client.json`이 비어 있으면(`KRATOS_HOOK_URL` 미설정) 연결을 받지 않고 종료 신호를 기다립니다([훅 요청 토큰](../features/guest.md#훅-요청-토큰)) |
| `config` | 환경 변수와 `kratos.env`, `hydra.env`를 검사하고, Envoy 설정과 Kratos, Hydra 추가 설정, Smokescreen 설정, 훅 클라이언트 파일(`/hook-client`)을 생성한 뒤 종료합니다. `--kratos-environment <경로>`, `--hydra-environment <경로>`를 지정하면 `.env`의 값으로 만든 Kratos, Hydra 설정(데이터베이스 주소, 비밀 값, 주소, 토큰 유효 시간)을 그 경로에 파일로 씁니다 |

!!! tip "설정 값 검증"
    네트워크 없이 컨테이너를 실행하면 환경 변수 값이 올바른지 확인할 수 있습니다. 값이 잘못되어 있으면 원인을 한 줄 출력하고 즉시 종료합니다.

    ```bash
    docker run --rm --network none -e GUEST_ENABLED=true ko.local/policy:latest
    ```

## hook-client 실행 구성

`hook-client` 컨테이너는 policy 이미지의 `hook-client` 명령을 실행하며, `config`가 쓴 `/hook-client/client.json`을 읽기 전용 볼륨으로 받습니다. Envoy는 이 볼륨을 사용하지 않습니다.

`KRATOS_HOOK_URL`을 설정하면 `hook-client`가 `127.0.0.1:9002`에서 Envoy의 ext_proc 요청을 받습니다. 첫 훅 요청에서 Hydra에 클라이언트를 등록하고 토큰을 받습니다. 서비스 시작과 gRPC 상태 확인은 Hydra를 호출하지 않습니다.

파일을 읽을 수 없거나 내용이 올바르지 않으면 종료 코드 1로 종료합니다. 설정하지 않아 파일이 비어 있으면 연결을 받지 않고 종료 신호를 기다립니다.

호출 순서는 [훅 요청 Flow](../contribute/services.md#훅-요청-flow), 응답별 원인과 구현 위치는 [hook-client](../contribute/hook-client.md)에 있습니다.

## Smokescreen 이미지

Smokescreen은 Client ID Metadata Document와 `private_key_jwt` 클라이언트의 키를 가져오는 연결이 거치는 HTTP CONNECT 프록시입니다. 이미지는 `ghcr.io/onprem-hipster-timer/auth/smokescreen`에 게시되어 있습니다. `.github/workflows/image.yml`이 policy 이미지와 같은 태그로 게시합니다.

Smokescreen의 버전은 `go.mod`의 `tool` 지시문에 있습니다.

직접 빌드하려면 저장소 루트에서 다음 명령을 실행합니다.

```bash
go run github.com/google/ko@v0.19.1 build --local --base-import-paths github.com/stripe/smokescreen
```

`--local` 옵션을 사용하면 이미지가 로컬 Docker에 `ko.local/smokescreen:<digest>`와 `ko.local/smokescreen:latest`로 등록됩니다.

Smokescreen은 `config`가 쓴 설정 파일(`/config/smokescreen.json`)을 읽고 `127.0.0.1`에서만 연결을 받습니다.

문서와 키의 연결은 모두 Envoy의 클라이언트 정보 리스너가 요청합니다. Envoy는 호스트 이름으로 CONNECT를 요청하고, Smokescreen이 이름을 풀어 확인한 주소로 연결합니다.

`CLIENT_ID_METADATA_RESOLVER`를 설정하면 `config`가 `smokescreen.json`의 `resolver_addresses`에 policy 서비스가 DNS 질의를 받는 주소를 씁니다. 설정하지 않으면 이 항목이 없고 시스템의 이름 풀이를 씁니다([문서 주소의 이름 풀이](../features/client-id-metadata.md#문서-주소의-이름-풀이)).

연결 시간 제한은 Envoy가 문서와 키에 연결하는 시간의 상한과 같습니다. 동시에 여는 CONNECT 터널의 수는 policy 서비스가 동시에 받는 문서 수의 상한과 같으며, 문서와 키의 연결을 합해 셉니다.

`deny_ranges`에는 [연결하지 않는 주소](../features/client-id-metadata.md#연결하지-않는-주소)의 대역이 들어갑니다.

Smokescreen은 `smokescreen.json`의 `deny_ranges`와 상관없이 아래 주소에도 연결하지 않습니다.

- 전역 유니캐스트가 아닌 주소(지정되지 않은 주소, 루프백, 멀티캐스트, 링크 로컬, IPv4 브로드캐스트)
- 사설 대역(`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `fc00::/7`)
- CGNAT 대역(`100.64.0.0/10`)
- IPv4를 담은 IPv6 대역(`64:ff9b::/96`, `64:ff9b:1::/48`, `2002::/16`, `2001::/32`)
- Smokescreen 자신의 네트워크 인터페이스 주소(시작할 때 읽은 주소)

`config`가 쓰는 `smokescreen.json`에는 `allow_ranges`와 `most_specific_ip_rules`가 없어, 이 주소로 가는 연결을 허용하는 예외가 없습니다.

Smokescreen은 연결하는 포트를 제한하지 않습니다. 배포 환경의 네트워크 설정(Kubernetes NetworkPolicy, 호스트 방화벽)에서 인터넷으로 나가는 연결을 TCP 443으로 제한하세요. 데이터베이스, SMTP 서버처럼 정해진 곳으로 가는 연결은 그 주소와 포트만 따로 허용합니다.

## Compose 서비스

`deploy/compose.yaml`에 정의된 서비스입니다.

| 서비스 | 이미지 | 하는 일 | 실행 |
| --- | --- | --- | --- |
| `config` | policy 이미지(`config` 명령) | 환경 변수를 검사하고 Envoy 설정, Kratos와 Hydra 추가 설정, Smokescreen 설정, 훅 클라이언트 파일을 `config`, `hook-client` 볼륨에 씁니다 | 한 번 실행하고 종료. 네트워크 없이 실행 |
| `envoy` | `envoyproxy/envoy` | 모든 요청을 받습니다. 호스트에 여는 포트는 이 서비스에만 있습니다 | policy 서비스가 연결을 받을 때까지 기다린 뒤 실행. `/health/alive`가 200이면 정상 |
| `policy` | policy 이미지 | Envoy의 ext_proc 호출을 받아 요청을 검사합니다 | 계속 실행 |
| `consent` | policy 이미지(`consent` 명령) | Hydra의 인가 요청을 처리합니다 | 계속 실행 |
| `hook-client` | policy 이미지(`hook-client` 명령) | Envoy 훅 리스너가 훅 요청에 넣을 토큰을 줍니다. `hook-client` 볼륨의 훅 클라이언트 파일을 읽습니다 | 계속 실행. `KRATOS_HOOK_URL`을 설정하지 않았으면 연결을 받지 않고 대기 |
| `smokescreen` | Smokescreen 이미지 | Client ID Metadata Document와 `private_key_jwt` 클라이언트의 키를 가져오는 연결을 중계합니다 | 계속 실행 |
| `kratos-migrate`, `hydra-migrate` | `oryd/kratos`, `oryd/hydra` | 데이터베이스 스키마를 이미지 버전에 맞춥니다 | `kratos`, `hydra`보다 먼저 한 번 실행하고 종료 |
| `kratos` | `oryd/kratos` | 계정, 로그인, 세션을 처리하고 대기열의 메일을 발송합니다(`--watch-courier`) | 계속 실행 |
| `hydra` | `oryd/hydra` | OAuth 2.0과 OpenID Connect를 처리합니다 | 계속 실행 |
| `kratos-cleanup`, `hydra-janitor` | `oryd/kratos`, `oryd/hydra` | 만료된 행을 데이터베이스에서 지웁니다([데이터 정리](../start/cleanup.md)) | `up`으로는 실행되지 않고 명령으로 실행 |

`config`를 뺀 서비스는 `envoy`의 네트워크 네임스페이스에서 실행되어 서로 `127.0.0.1`로 연결합니다([네트워크 구성](#네트워크-구성)). `config`가 다시 실행되거나 `envoy`가 재시작되면 이 서비스들도 함께 재시작합니다.

서비스별 정의는 다음과 같습니다.

??? note "config"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:config:start" end="# docs:config:end" %}
    ```

??? note "envoy"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:envoy:start" end="# docs:envoy:end" %}
    ```

??? note "policy"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:policy:start" end="# docs:policy:end" %}
    ```

??? note "consent"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:consent:start" end="# docs:consent:end" %}
    ```

??? note "smokescreen"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:smokescreen:start" end="# docs:smokescreen:end" %}
    ```

??? note "kratos-migrate, kratos, kratos-cleanup"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:kratos:start" end="# docs:kratos:end" %}
    ```

??? note "hydra-migrate, hydra, hydra-janitor"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:hydra:start" end="# docs:hydra:end" %}
    ```

??? note "hook-client"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:hook-client:start" end="# docs:hook-client:end" %}
    ```

## Kubernetes 구성

`deploy/kustomization.yaml`이 `deploy/kubernetes/`의 매니페스트와 운영자 설정 파일로 다음 객체를 만듭니다. 모든 객체에는 `app.kubernetes.io/part-of: auth` 레이블이 붙습니다.

| 객체 | 내용 |
| --- | --- |
| Deployment `auth` | Pod 하나. init 컨테이너 `config`, `kratos-migrate`, `hydra-migrate`가 차례로 실행된 뒤 `envoy`, `policy`, `consent`, `smokescreen`, `kratos`, `hydra`, `hook-client` 컨테이너가 실행됩니다 |
| Service `auth` | Envoy의 8080 포트 |
| Secret `auth-env` | `.env`. `config`, `policy`, `consent` 컨테이너가 각자 읽는 변수만 받습니다 |
| Secret `kratos-env`, `hydra-env` | `kratos.env`, `hydra.env`. `kratos`, `hydra` 컨테이너의 환경 변수 |
| ConfigMap `kratos-config`, `hydra-config` | `kratos.yml`, identity schema, `hydra.yml` |

Secret과 ConfigMap의 이름 끝에는 내용의 해시가 붙습니다. 설정 파일이 바뀌면 이름이 바뀌어 Pod를 새로 만듭니다.

??? note "deploy/kustomization.yaml"
    ```yaml
    {% include "../../deploy/kustomization.yaml" %}
    ```

??? note "deploy/kubernetes/deployment.yaml"
    ```yaml
    {% include "../../deploy/kubernetes/deployment.yaml" %}
    ```

### 선택 구성

`kustomization.yaml`의 `components`에 넣어 사용합니다.

| 구성 | 만드는 객체 | 내용 |
| --- | --- | --- |
| `kubernetes/admin` | Service `auth-admin` | [관리 리스너](../features/admin-api.md)(8081)를 엽니다. `.env`의 `AUTH_ADMIN_LISTEN` 값은 사용하지 않습니다. 클러스터 안의 Pod는 이 Service에 접근할 수 있으며, 접근할 Pod를 제한하려면 NetworkPolicy를 둡니다 |
| `kubernetes/cleanup` | CronJob `kratos-cleanup`, `hydra-janitor` | [데이터 정리](../start/cleanup.md) |
| `screens`(`examples/screens/serve/`를 복사한 디렉터리) | Deployment `screens`, Service `screens` | [예시 웹 서버](../start/screens.md#예시-웹-서버) |

### Compose와 다른 점

| 항목 | Kubernetes |
| --- | --- |
| `AUTH_LISTEN`, `POLICY_IMAGE`, `SMOKESCREEN_IMAGE`, `AUTH_ADMIN_LISTEN` | 사용하지 않습니다. 요청은 Service가 받고, policy 이미지와 Smokescreen 이미지는 `kustomization.yaml`의 `images`에 지정합니다 |
| `kratos.env`, `hydra.env` | 바꿀 설정이 없어도 파일이 있어야 합니다 |
| 설정 파일의 값 | 따옴표와 `${...}`를 쓰지 않습니다. 따옴표도 값의 일부로 전달됩니다 |
| 값의 사전 확인 | `run --rm config`에 해당하는 명령이 없습니다. 새 Pod의 `config`가 검사합니다 |
| `config`의 실패 | Pod가 `config`를 다시 실행하며, 값을 고쳐 적용할 때까지 시작되지 않습니다 |
| 이전 설정 | 설정을 바꾸기 전의 Secret과 ConfigMap, 뺀 선택 구성의 객체가 클러스터에 남습니다 |
| 이전 버전으로 되돌리기 | Deployment가 이전 버전을 남기지 않아 `kubectl rollout undo`를 쓸 수 없습니다. 설정 파일을 되돌려 다시 적용합니다 |

### 이전 설정의 객체 삭제

지금의 구성에 없는 객체를 적용하면서 함께 삭제합니다. 현재 네임스페이스에서 `app.kubernetes.io/part-of=auth` 레이블이 붙은 객체 중 `kubectl apply`로 만든 것만 대상입니다.

```bash
kubectl apply -k "$DEPLOY" --prune -l app.kubernetes.io/part-of=auth \
  --prune-allowlist=core/v1/Secret --prune-allowlist=core/v1/ConfigMap \
  --prune-allowlist=core/v1/Service --prune-allowlist=apps/v1/Deployment \
  --prune-allowlist=batch/v1/CronJob
```

`--prune`은 kubectl의 알파 기능입니다. `kubernetes/cleanup`을 빼고 실행하면 CronJob과, 그 CronJob에서 만든 Job이 함께 삭제됩니다.

## 네트워크 구성

실행 중인 서비스는 Envoy의 네트워크 네임스페이스를 공유하고(Compose는 `network_mode: service:envoy`, Kubernetes는 같은 Pod) `127.0.0.1`로 통신합니다. Compose의 `config`는 네트워크 없이 실행합니다.

policy 서비스, 인가 서비스, `hook-client`, Smokescreen, Kratos, Hydra는 `127.0.0.1`에서만 연결을 받으며 이 주소는 바꿀 수 없습니다. 네임스페이스 안의 통신은 평문 HTTP와 gRPC입니다.

### 전제 조건

네임스페이스 안의 통신을 암호화하지 않는 구성은 다음 조건에서 성립합니다. Kratos와 Hydra의 관리 API에는 접근 제어가 없으므로, 네임스페이스 안에서 실행되는 프로세스는 관리 API를 호출할 수 있습니다.

=== "Compose"

    | 조건 | 내용 |
    | --- | --- |
    | 네임스페이스를 공유하는 컨테이너 | `deploy/compose.yaml`의 컨테이너만 둡니다. 다른 컨테이너에 `network_mode: service:envoy`를 지정하지 않습니다 |
    | 호스트에 여는 포트 | Envoy의 포트(`AUTH_LISTEN`, 설정했다면 `AUTH_ADMIN_LISTEN`)만 엽니다. Kratos, Hydra, policy 서비스, 인가 서비스, Smokescreen의 포트는 열지 않습니다 |
    | Envoy가 연결된 네트워크 | 이 배포의 기본 네트워크에 다른 컨테이너를 연결하지 않습니다 |
    | 호스트 네트워크 | 컨테이너에 `network_mode: host`를 지정하지 않습니다 |

=== "Kubernetes"

    | 조건 | 내용 |
    | --- | --- |
    | Pod의 컨테이너 | `deploy/kubernetes/deployment.yaml`의 컨테이너만 둡니다. Pod에 다른 컨테이너를 추가하지 않습니다 |
    | Service로 여는 포트 | Envoy의 포트(8080, `kubernetes/admin`을 넣었다면 8081)만 엽니다. Kratos, Hydra, policy 서비스, 인가 서비스, Smokescreen의 포트는 열지 않습니다 |
    | 호스트 네트워크 | Pod에 `hostNetwork`를 지정하지 않습니다 |

컨테이너는 `NET_RAW` capability 없이 실행됩니다.

### 네임스페이스 밖의 구간

다음 구간은 네임스페이스 밖을 지나며, 암호화 여부는 운영자의 설정이 정합니다. 같은 호스트 안에서만 연결되는 구간이 아니라면 암호화를 설정하세요.

| 구간 | 설정 | 권장 값 |
| --- | --- | --- |
| 앞단 프록시 → Envoy | `AUTH_LISTEN`(Kubernetes는 Service `auth`) | Envoy는 평문 HTTP로 받습니다. 프록시가 다른 호스트에 있으면 프록시와 Envoy 사이를 TLS를 종료하는 프록시나 암호화된 터널로 연결하고, `AUTH_LISTEN`은 그 연결만 닿는 주소로 지정합니다. `ORIGIN_HEADER_VALUE`는 요청의 출처를 확인하는 값이며 통신을 암호화하지 않습니다 |
| Kratos, Hydra → PostgreSQL | `DATABASE_OPTIONS` | `sslmode=verify-full`. 서버 인증서를 검증할 수 없으면 `sslmode=require` |
| Kratos → SMTP 서버 | `KRATOS_SMTP_URI` | `smtps://` 주소, 또는 STARTTLS를 지원하는 서버의 `smtp://` 주소. `smtp://` 주소의 서버가 STARTTLS를 지원하지 않으면 Kratos는 메일을 보내지 않습니다 |
| Envoy → 애플리케이션 훅 | `KRATOS_HOOK_URL` | `https://` 주소 |
| policy 서비스 → 메일 제출 훅 | `MAIL_SUBMIT_HOOK_URL` | `https://` 주소 |
| Envoy → 관리 토큰의 JWKS | `ADMIN_JWT_JWKS_URI` | `https://` 주소 |
| Smokescreen → Client ID Metadata Document 주소 | 없음 | 설정할 것이 없습니다. 문서 주소는 언제나 `https://`이고, Envoy가 Smokescreen의 터널 위에서 TLS로 연결합니다 |
| Smokescreen → `private_key_jwt` 클라이언트의 `jwks_uri` 주소 | 없음 | 설정할 것이 없습니다. `jwks_uri`는 언제나 `https://`이고, Envoy가 Smokescreen의 터널 위에서 TLS로 연결합니다 |
| Envoy → DNS over HTTPS resolver | `CLIENT_ID_METADATA_RESOLVER`, `CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER` | 권장 값이 따로 없습니다. 두 값은 `https://` 주소만 받습니다 |

구간별 키 교환은 [양자내성](post-quantum.md)에 정리되어 있습니다.
