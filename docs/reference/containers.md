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
| `consent` | 승인 서비스. Hydra의 승인 요청을 처리합니다 |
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

??? note "kratos-migrate, kratos"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:kratos:start" end="# docs:kratos:end" %}
    ```

??? note "hydra-migrate, hydra"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:hydra:start" end="# docs:hydra:end" %}
    ```
