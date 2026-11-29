# 이미지와 Envoy 설정

policy 서비스 이미지는 ko로 만들고, Envoy는 공식 이미지에 저장소의 설정 파일을 넣어 띄웁니다.

## policy 이미지

Dockerfile은 없습니다. ko가 기본 베이스 이미지에 정적 바이너리를 얹습니다. CI가 쓰는 명령은 다음과 같고, 저장소 루트에서 그대로 돌립니다.

```yaml
{% include "../../.github/workflows/ci.yml" start="# docs:image:start" end="# docs:image:end" %}
```

`--local`은 이미지를 로컬 Docker에 `ko.local/policy:<digest>`와 `ko.local/policy:latest`로 넣습니다. 이미지는 사용자 `65532`로 `/ko-app/policy`를 실행하고, [포트](architecture.md#포트) 표의 policy 서비스 주소에서 받습니다. 설정은 [환경 변수](configuration.md#policy-서비스의-환경-변수)로 넘깁니다.

!!! tip "설정 값 확인"
    네트워크 없이 이미지를 띄우면 환경 변수를 읽는 단계까지 돕니다. 시작하지 못하는 값이면 이유를 한 줄 남기고 바로 끝납니다.

    ```bash
    docker run --rm --network none -e GUEST_ENABLED=true ko.local/policy:latest
    ```

## Envoy 설정

Envoy는 `deploy/envoy.json` 하나로 돕니다. 배포마다 다른 값이 없으므로 고치지 않고 씁니다. `deploy/compose.yaml`은 이 파일을 `/etc/envoy/envoy.json`에 읽기 전용으로 넣고 `-c`로 넘깁니다([컨테이너 구성](running.md#컨테이너-구성)).

쓸 Envoy 이미지로 설정을 읽을 수 있는지는 `--mode validate`로 확인합니다. 배포 디렉터리(`DEPLOY`)의 `.env`를 채운 뒤에 돌립니다.

```bash
docker compose -f "$DEPLOY/compose.yaml" run --rm --no-deps envoy --mode validate -c /etc/envoy/envoy.json
```

읽을 수 있으면 `configuration '/etc/envoy/envoy.json' OK`를 출력합니다.
