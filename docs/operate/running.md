# 네 프로세스 띄우기

네 프로세스는 한 네트워크 네임스페이스를 함께 써야 합니다. policy 서비스, Kratos, Hydra는 `127.0.0.1`에서 받고, Envoy와 policy 서비스는 그 주소로 부릅니다([포트](architecture.md#포트)). 이 페이지는 통합 테스트의 배치(`integration/compose.yaml`)를 예로 듭니다. 그 배치는 메모리 저장소와 테스트용 값을 쓰는 시험용이고, 배포 절차가 아닙니다.

## 네임스페이스 나누기

`envoy` 컨테이너가 네트워크 네임스페이스를 갖고, `kratos`, `hydra`, 테스트 컨테이너는 `network_mode: service:envoy`로 그 네임스페이스에 붙습니다. 그래서 모두 같은 `127.0.0.1`을 봅니다.

통합 테스트에는 policy 컨테이너가 없습니다. 테스트 프로세스가 policy 서비스를 띄우기 때문입니다. policy 이미지를 띄울 때도 같은 방식으로 Envoy의 네임스페이스에 붙입니다.

compose 파일은 호스트에 포트를 열지 않습니다. 운영에서는 Envoy가 받는 포트만 바깥에서 닿게 하고, 나머지 포트는 네임스페이스 밖에 열지 않습니다.

## 각 컨테이너의 실행

| 컨테이너 | 명령 | 환경 변수 | 마운트 |
| --- | --- | --- | --- |
| Envoy | `-c /etc/envoy/envoy.json --log-level warn` | 없음 | `deploy/envoy.json` → `/etc/envoy/envoy.json` |
| Kratos | `serve -c /etc/config/kratos/kratos.yml --dev --sqa-opt-out` | `DSN=memory` | `integration/kratos/` → `/etc/config/kratos` |
| Hydra | `serve all -c /etc/config/hydra/hydra.yml --dev --sqa-opt-out` | `DSN=memory` | `integration/hydra/` → `/etc/config/hydra` |

- Kratos 설정은 identity schema를 `file:///etc/config/kratos/...`로 읽으므로 schema 파일을 설정 파일과 같은 디렉터리에 넣습니다.
- `--sqa-opt-out`은 Ory의 익명 사용 통계를 보내지 않게 합니다.
- `--dev`는 보안 검사를 끄는 개발용 옵션입니다. Hydra는 `--dev` 없이는 `http` issuer로 시작하지 않습니다(`issuer URL scheme must be HTTPS unless development mode is enabled`). issuer가 `https`면 `--dev` 없이 시작하고 평문 HTTP로 받습니다. Kratos는 `--dev` 없이도 평문 HTTP에서 API 플로우가 돕니다.
- `DSN=memory`는 프로세스 메모리에 저장하므로 컨테이너를 다시 띄우면 identity, 세션, 클라이언트, 서명 키가 모두 사라집니다.

## 관리 API

통합 테스트 설정에서 Kratos 관리 API는 `127.0.0.1:4434`, Hydra 관리 API는 `127.0.0.1:4445`에서 받습니다. 같은 네임스페이스 안에서만 닿고, Envoy는 이 주소로 넘기지 않습니다. 게스트 identity를 만드는 프로세스(Kratos의 `/admin/identities`)는 이 네임스페이스 안에서 관리 API를 부릅니다. 통합 테스트는 테스트 컨테이너에서 부릅니다.

## 운영에서 바꿀 것

compose 파일과 `integration/` 설정을 운영에 쓰려면 적어도 다음을 바꿉니다.

- `DSN`: Kratos와 Hydra 각각의 데이터베이스 DSN
- 비밀 값: Kratos의 `secrets.default`, `secrets.cookie`, `secrets.cipher`, Hydra의 `secrets.system`. 저장소의 값은 공개된 테스트용 값입니다
- 주소: Kratos의 `serve.public.base_url`과 Hydra의 `urls.self.issuer`를 바깥 주소로([설정](configuration.md))
- `--dev`: 빼고, Hydra issuer는 `https`로
- 메일: Kratos `courier.smtp`([설정](configuration.md#메일))

## compose 파일

```yaml
{% include "../../integration/compose.yaml" %}
```
