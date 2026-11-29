# 이미지와 Envoy 설정

policy 서비스 이미지는 ko로 빌드합니다. Envoy는 공식 이미지에 저장소의 설정 파일을 마운트해 실행합니다.

## policy 이미지

Dockerfile은 사용하지 않습니다. ko가 기본 베이스 이미지 위에 정적 바이너리를 올려 이미지를 만듭니다. 저장소 루트에서 CI와 동일한 명령을 실행합니다.

```yaml
{% include "../../.github/workflows/ci.yml" start="# docs:image:start" end="# docs:image:end" %}
```

`--local` 옵션을 사용하면 이미지가 로컬 Docker에 `ko.local/policy:<digest>`와 `ko.local/policy:latest`로 등록됩니다. 컨테이너는 사용자 `65532`로 `/ko-app/policy`를 실행하며, [포트](architecture.md#포트) 표의 policy 서비스 주소에서 요청을 받습니다. 설정은 [환경 변수](configuration.md#policy-서비스의-환경-변수)로 전달합니다.

!!! tip "설정 값 검증"
    네트워크 없이 컨테이너를 실행하면 환경 변수 값이 올바른지 확인할 수 있습니다. 값이 잘못되어 있으면 원인을 한 줄 출력하고 즉시 종료합니다.

    ```bash
    docker run --rm --network none -e GUEST_ENABLED=true ko.local/policy:latest
    ```

## Envoy 설정

Envoy 설정 파일은 `deploy/envoy.json` 하나입니다. 배포 환경에 따라 달라지는 값이 없으므로 수정하지 않고 그대로 사용합니다. `deploy/compose.yaml`은 이 파일을 `/etc/envoy/envoy.json`에 읽기 전용으로 마운트하고 `-c` 옵션으로 지정합니다([컨테이너 구성](running.md#컨테이너-구성)).

사용할 Envoy 이미지가 설정 파일을 읽을 수 있는지는 `--mode validate`로 확인합니다. 배포 디렉터리(`DEPLOY`)의 `.env`를 작성한 뒤에 실행하세요.

```bash
docker compose -f "$DEPLOY/compose.yaml" run --rm --no-deps envoy --mode validate -c /etc/envoy/envoy.json
```

설정이 올바르면 `configuration '/etc/envoy/envoy.json' OK`가 출력됩니다.
