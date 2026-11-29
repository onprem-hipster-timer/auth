# 이미지와 Envoy 설정

policy 서비스 이미지는 ko로 만들고, Envoy는 공식 이미지에 이 저장소가 만든 설정 파일을 넣어 띄웁니다. 아래 명령은 모두 저장소 루트에서 돌립니다.

## policy 이미지 만들기

Dockerfile은 없습니다. ko가 기본 베이스 이미지(Chainguard `static`)에 정적 바이너리를 얹습니다.

```bash
go run github.com/google/ko@v0.19.1 build --local --base-import-paths ./cmd/policy
```

`--local`은 이미지를 로컬 Docker에 `ko.local/policy:<digest>`와 `ko.local/policy:latest`로 넣습니다. 이미지는 사용자 `65532`로 `/ko-app/policy`를 실행하고, [포트](architecture.md#포트) 표의 policy 서비스 주소에서 받습니다. 설정은 [환경 변수](configuration.md#policy-서비스의-환경-변수)로 넘깁니다.

```bash
docker run --rm --network none -e GUEST_ENABLED=true ko.local/policy:latest
```

위처럼 게스트 규칙에 필요한 값 없이 띄우면 이유를 한 줄 남기고 바로 끝납니다. 설정을 확인할 때 씁니다.

## Envoy 설정 만들기

`deploy/envoy.json`은 `cmd/envoyconfig`가 만듭니다. 손으로 고치지 않습니다.

```bash
go run ./cmd/envoyconfig deploy/envoy.json
```

설정에는 배포마다 다른 값이 없으므로 저장소의 파일을 그대로 씁니다. 공식 Envoy 이미지에 파일을 넣고 `-c`로 넘깁니다. `integration/compose.yaml`의 `envoy` 서비스가 그 예입니다.

쓸 Envoy 이미지로 설정을 읽을 수 있는지는 `--mode validate`로 확인합니다. 아래는 compose 파일에 적힌 이미지로 확인하는 명령입니다.

```bash
docker compose -p auth-skel -f integration/compose.yaml run --rm --no-deps envoy --mode validate -c /etc/envoy/envoy.json
```

읽을 수 있으면 `configuration '/etc/envoy/envoy.json' OK`를 출력합니다.
