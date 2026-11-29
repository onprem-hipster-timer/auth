# policy 이미지

policy 서비스 이미지는 ko로 빌드합니다. 저장소 루트에서 실행합니다.

```yaml
{% include "../../.github/workflows/ci.yml" start="# docs:image:start" end="# docs:image:end" %}
```

`--local` 옵션을 사용하면 이미지가 로컬 Docker에 `ko.local/policy:<digest>`와 `ko.local/policy:latest`로 등록됩니다.

이 이미지는 두 가지 용도로 실행됩니다.

| 명령 | 용도 |
| --- | --- |
| (기본) | policy 서비스. Envoy의 ext_proc 호출을 받습니다 |
| `config` | 환경 변수로 Envoy 설정과 Kratos 추가 설정을 생성하고 종료합니다 |

!!! tip "설정 값 검증"
    네트워크 없이 컨테이너를 실행하면 환경 변수 값이 올바른지 확인할 수 있습니다. 값이 잘못되어 있으면 원인을 한 줄 출력하고 즉시 종료합니다.

    ```bash
    docker run --rm --network none -e GUEST_ENABLED=true ko.local/policy:latest
    ```
