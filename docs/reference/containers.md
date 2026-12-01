# 컨테이너와 이미지

## policy 이미지

policy 서비스 이미지는 ko로 빌드합니다. 저장소 루트에서 실행합니다.

```yaml
{% include "../../.github/workflows/ci.yml" start="# docs:image:start" end="# docs:image:end" %}
```

`--local` 옵션을 사용하면 이미지가 로컬 Docker에 `ko.local/policy:<digest>`와 `ko.local/policy:latest`로 등록됩니다.

이 이미지는 세 가지 용도로 실행됩니다.

| 명령 | 용도 |
| --- | --- |
| (기본) | policy 서비스. Envoy의 ext_proc 호출을 받습니다 |
| `consent` | 인가 서비스. Hydra의 인가 요청을 처리합니다 |
| `config` | 환경 변수와 `kratos.env`, `hydra.env`를 검사하고, Envoy 설정과 Kratos, Hydra 추가 설정을 생성한 뒤 종료합니다 |

!!! tip "설정 값 검증"
    네트워크 없이 컨테이너를 실행하면 환경 변수 값이 올바른지 확인할 수 있습니다. 값이 잘못되어 있으면 원인을 한 줄 출력하고 즉시 종료합니다.

    ```bash
    docker run --rm --network none -e GUEST_ENABLED=true ko.local/policy:latest
    ```

## Compose 서비스

`deploy/compose.yaml`에 정의된 서비스입니다.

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

??? note "kratos-migrate, kratos, kratos-cleanup"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:kratos:start" end="# docs:kratos:end" %}
    ```

??? note "hydra-migrate, hydra, hydra-janitor"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:hydra:start" end="# docs:hydra:end" %}
    ```

## 네트워크 구성

Envoy를 제외한 컨테이너는 Envoy의 네트워크 네임스페이스를 공유하고(`network_mode: service:envoy`) `127.0.0.1`로 통신합니다. policy 서비스, 인가 서비스, Kratos, Hydra는 `127.0.0.1`에서만 연결을 받으며 이 주소는 바꿀 수 없습니다. 네임스페이스 안의 통신은 평문 HTTP와 gRPC입니다.

### 전제 조건

네임스페이스 안의 통신을 암호화하지 않는 구성은 다음 조건에서 성립합니다. Kratos와 Hydra의 관리 API에는 접근 제어가 없으므로, 네임스페이스 안에서 실행되는 프로세스는 관리 API를 호출할 수 있습니다.

| 조건 | 내용 |
| --- | --- |
| 네임스페이스를 공유하는 컨테이너 | `deploy/compose.yaml`의 컨테이너만 둡니다. 다른 컨테이너에 `network_mode: service:envoy`를 지정하지 않습니다 |
| 호스트에 여는 포트 | Envoy의 포트(`AUTH_LISTEN`, 설정했다면 `AUTH_ADMIN_LISTEN`)만 엽니다. Kratos, Hydra, policy 서비스, 인가 서비스의 포트는 열지 않습니다 |
| Envoy가 연결된 네트워크 | 이 배포의 기본 네트워크에 다른 컨테이너를 연결하지 않습니다 |
| 호스트 네트워크 | 컨테이너에 `network_mode: host`를 지정하지 않습니다 |

컨테이너는 `NET_RAW` capability 없이 실행됩니다.

### 네임스페이스 밖의 구간

다음 구간은 네임스페이스 밖을 지나며, 암호화 여부는 운영자의 설정이 정합니다. 같은 호스트 안에서만 연결되는 구간이 아니라면 암호화를 설정하세요.

| 구간 | 설정 | 권장 값 |
| --- | --- | --- |
| 앞단 프록시 → Envoy | `AUTH_LISTEN` | Envoy는 평문 HTTP로 받습니다. 프록시가 다른 호스트에 있으면 프록시와 Envoy 사이를 TLS를 종료하는 프록시나 암호화된 터널로 연결하고, `AUTH_LISTEN`은 그 연결만 닿는 주소로 지정합니다. `ORIGIN_HEADER_VALUE`는 요청의 출처를 확인하는 값이며 통신을 암호화하지 않습니다 |
| Kratos, Hydra → PostgreSQL | `DATABASE_OPTIONS` | `sslmode=verify-full`. 서버 인증서를 검증할 수 없으면 `sslmode=require` |
| Kratos → SMTP 서버 | `KRATOS_SMTP_URI` | `smtps://` 주소, 또는 STARTTLS를 지원하는 서버의 `smtp://` 주소. `smtp://` 주소의 서버가 STARTTLS를 지원하지 않으면 Kratos는 메일을 보내지 않습니다 |
| Kratos → 애플리케이션 훅 | `KRATOS_HOOK_URL` | `https://` 주소 |
| policy 서비스 → 메일 제출 훅 | `MAIL_SUBMIT_HOOK_URL` | `https://` 주소 |
| Envoy → 관리 토큰의 JWKS | `ADMIN_JWT_JWKS_URI` | `https://` 주소 |
