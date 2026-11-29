# 이미지와 Envoy 설정

## policy 이미지

policy 서비스 이미지는 ko로 빌드합니다. 저장소 루트에서 실행합니다.

```yaml
{% include "../../.github/workflows/ci.yml" start="# docs:image:start" end="# docs:image:end" %}
```

`--local` 옵션을 사용하면 이미지가 로컬 Docker에 `ko.local/policy:<digest>`와 `ko.local/policy:latest`로 등록됩니다. 설정은 [환경 변수](configuration.md#policy-서비스의-환경-변수)로 전달합니다.

!!! tip "설정 값 검증"
    네트워크 없이 컨테이너를 실행하면 환경 변수 값이 올바른지 확인할 수 있습니다. 값이 잘못되어 있으면 원인을 한 줄 출력하고 즉시 종료합니다.

    ```bash
    docker run --rm --network none -e GUEST_ENABLED=true ko.local/policy:latest
    ```

## Envoy 설정

Envoy 설정 파일은 `deploy/envoy.json`이며, 수정하지 않고 그대로 사용합니다.

사용할 Envoy 이미지가 설정 파일을 읽을 수 있는지는 `--mode validate`로 확인합니다. 배포 디렉터리(`DEPLOY`)의 `.env`를 작성한 뒤에 실행하세요.

```bash
docker compose -f "$DEPLOY/compose.yaml" run --rm --no-deps envoy --mode validate -c /etc/envoy/envoy.json
```

설정이 올바르면 `configuration '/etc/envoy/envoy.json' OK`가 출력됩니다.
