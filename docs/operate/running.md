# 템플릿으로 띄우기

`deploy/`는 그대로 띄울 수 있는 템플릿입니다. 복사하고, 값을 채우고, 띄우고, 요청으로 확인합니다. 통합 테스트도 같은 템플릿을 띄웁니다.

## 템플릿이 필요로 하는 것

- 네 프로세스(Envoy, policy 서비스, Kratos, Hydra)가 함께 쓰는 루프백 주소(한 네트워크 네임스페이스)
- 바깥에서 들어오는 포트 하나(Envoy)
- Kratos와 Hydra가 쓸 데이터베이스
- Kratos가 메일을 보낼 SMTP 서버
- 선택 기능을 켰을 때 그 기능이 부르는 곳으로 나가는 연결([바깥으로 보내는 요청](logs-and-outbound.md#바깥으로-보내는-요청))

`deploy/compose.yaml`은 이것을 Docker Compose로 묶습니다. `envoy` 컨테이너가 네트워크 네임스페이스를 갖고, 나머지는 `network_mode: service:envoy`로 그 네임스페이스에 붙어 `127.0.0.1`을 함께 씁니다.

## 1. 템플릿 복사하기

저장소 루트에서 돌립니다. `DEPLOY`에는 배포 디렉터리를 넣습니다. compose 프로젝트 이름은 이 디렉터리 이름이 됩니다.

```bash
DEPLOY=../auth-deploy
cp -r deploy "$DEPLOY"
cp "$DEPLOY/env.example" "$DEPLOY/.env"
```

## 2. 값 채우기

`$DEPLOY/.env`의 값을 채웁니다. 비어 있는 필수 값이 있으면 `docker compose`가 그 이름을 대며 시작하지 않습니다.

```bash
{% include "../../deploy/env.example" %}
```

비밀 값 넷은 아래 명령으로 만들어 넣을 수 있습니다.

```bash
sed -i "s|^KRATOS_SECRETS_DEFAULT=.*|KRATOS_SECRETS_DEFAULT=$(openssl rand -hex 32)|" "$DEPLOY/.env"
sed -i "s|^KRATOS_SECRETS_COOKIE=.*|KRATOS_SECRETS_COOKIE=$(openssl rand -hex 32)|" "$DEPLOY/.env"
sed -i "s|^KRATOS_SECRETS_CIPHER=.*|KRATOS_SECRETS_CIPHER=$(openssl rand -hex 16)|" "$DEPLOY/.env"
sed -i "s|^HYDRA_SECRETS_SYSTEM=.*|HYDRA_SECRETS_SYSTEM=$(openssl rand -hex 32)|" "$DEPLOY/.env"
```

!!! warning "AUTH_PUBLIC_URL은 https로"
    Hydra는 `http`로 시작하는 issuer로는 시작하지 않습니다(`issuer URL scheme must be HTTPS unless development mode is enabled`). Envoy는 평문 HTTP로 받으므로, TLS는 Envoy 앞에서 끝냅니다.

## 3. policy 이미지 만들기

!!! warning "POLICY_IMAGE는 직접 만들어 넣습니다"
    policy 이미지는 받을 수 있게 올려 둔 곳이 없습니다. 아래 명령으로 만들고 그 이름을 `POLICY_IMAGE`에 넣습니다.

저장소 루트에서 CI와 같은 명령을 돌립니다.

```yaml
{% include "../../.github/workflows/ci.yml" start="# docs:image:start" end="# docs:image:end" %}
```

이 명령은 이미지를 로컬 Docker에 `ko.local/policy:latest`로 넣습니다. 같은 호스트에서 띄우면 `POLICY_IMAGE=ko.local/policy:latest`입니다. 다른 호스트에서 띄우려면 그 호스트가 받을 수 있는 레지스트리에 올립니다. 자세한 내용은 [이미지와 Envoy 설정](build.md)에 있습니다.

## 4. 띄우기

```bash
docker compose -f "$DEPLOY/compose.yaml" up -d
```

`kratos-migrate`와 `hydra-migrate`가 데이터베이스 스키마를 만들거나 올리고 끝난 뒤에 Kratos와 Hydra가 시작합니다. Kratos는 `--watch-courier`로 큐의 메일을 `KRATOS_SMTP_URI`로 보냅니다.

## 5. 요청으로 확인하기

`URL`에는 `AUTH_LISTEN`으로 닿는 주소를 넣습니다. 차례로 Hydra discovery의 issuer, 가입 응답의 세션 토큰, 로그인 응답의 세션 토큰을 확인합니다.

```bash
URL=http://127.0.0.1:8080
curl -s "$URL/.well-known/openid-configuration" | python3 -c 'import json,sys; print(json.load(sys.stdin)["issuer"])'
EMAIL=check-$(date +%s)@example.com
PASSWORD=$(openssl rand -base64 18)
FLOW=$(curl -s -H 'Accept: application/json' "$URL/identity/self-service/registration/api" | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')
curl -s -H 'Content-Type: application/json' -H 'Accept: application/json' -d "{\"method\":\"password\",\"traits\":{\"email\":\"$EMAIL\"},\"password\":\"$PASSWORD\"}" "$URL/identity/self-service/registration?flow=$FLOW" | python3 -c 'import json,sys; print("session_token" in json.load(sys.stdin))'
FLOW=$(curl -s -H 'Accept: application/json' "$URL/identity/self-service/login/api" | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')
curl -s -H 'Content-Type: application/json' -H 'Accept: application/json' -d "{\"method\":\"password\",\"identifier\":\"$EMAIL\",\"password\":\"$PASSWORD\"}" "$URL/identity/self-service/login?flow=$FLOW" | python3 -c 'import json,sys; print("session_token" in json.load(sys.stdin))'
```

```text
https://auth.example.com/
True
True
```

첫 줄은 `AUTH_PUBLIC_URL`에 `/`를 붙인 값입니다.

## 멈추기

```bash
docker compose -f "$DEPLOY/compose.yaml" down
```

## 템플릿의 컨테이너

아래는 `deploy/compose.yaml`의 서비스입니다. 이미지는 태그와 digest로 고정돼 있고, 이 저장소의 통합 테스트가 이 이미지로 돕니다.

??? note "envoy"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:envoy:start" end="# docs:envoy:end" %}
    ```

??? note "policy"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:policy:start" end="# docs:policy:end" %}
    ```

??? note "kratos-migrate, kratos"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:kratos:start" end="# docs:kratos:end" %}
    ```

??? note "hydra-migrate, hydra"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:hydra:start" end="# docs:hydra:end" %}
    ```

Kratos와 Hydra의 관리 API는 `127.0.0.1`에서만 받습니다(`deploy/kratos/kratos.yml`, `deploy/hydra/hydra.yml`). 같은 네임스페이스 안에서만 닿고 Envoy는 넘기지 않습니다. 게스트 identity를 만드는 프로세스는 이 네임스페이스 안에서 Kratos 관리 API(`/admin/identities`)를 부릅니다.
