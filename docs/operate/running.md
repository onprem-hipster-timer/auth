# 설치

`deploy/` 디렉터리의 Docker Compose 파일로 Envoy, policy 서비스, Kratos, Hydra를 한 번에 실행합니다.

## 준비 사항

- Docker와 Docker Compose
- Kratos와 Hydra가 각각 사용할 데이터베이스
- Kratos가 메일을 보낼 SMTP 서버
- TLS를 처리할 앞단 프록시. Envoy는 평문 HTTP만 받습니다.
- 게스트 기능이나 메일 제출 훅을 사용한다면 해당 주소로 나가는 네트워크 연결([외부 호출](logs-and-outbound.md#외부-호출))

## 1. 배포 파일 복사

저장소 루트에서 실행합니다. `DEPLOY`는 배포 파일을 둘 디렉터리입니다.

```bash
DEPLOY=../auth-deploy
cp -r deploy "$DEPLOY"
cp "$DEPLOY/env.example" "$DEPLOY/.env"
```

## 2. 값 설정

`$DEPLOY/.env`를 열어 값을 입력합니다. 필수 항목은 위쪽의 열 개이고, 나머지는 필요한 기능만 설정합니다. 각 항목의 설명은 [설정 항목](configuration.md#설정-항목)을 참고하세요.

??? note "deploy/env.example"
    ```bash
    {% include "../../deploy/env.example" %}
    ```

비밀 값 네 개는 다음 명령으로 생성해 넣을 수 있습니다.

```bash
sed -i "s|^KRATOS_SECRETS_DEFAULT=.*|KRATOS_SECRETS_DEFAULT=$(openssl rand -hex 32)|" "$DEPLOY/.env"
sed -i "s|^KRATOS_SECRETS_COOKIE=.*|KRATOS_SECRETS_COOKIE=$(openssl rand -hex 32)|" "$DEPLOY/.env"
sed -i "s|^KRATOS_SECRETS_CIPHER=.*|KRATOS_SECRETS_CIPHER=$(openssl rand -hex 16)|" "$DEPLOY/.env"
sed -i "s|^HYDRA_SECRETS_SYSTEM=.*|HYDRA_SECRETS_SYSTEM=$(openssl rand -hex 32)|" "$DEPLOY/.env"
```

!!! warning "https 주소 필수"
    Hydra는 issuer가 `http`로 시작하면 실행되지 않습니다(`issuer URL scheme must be HTTPS unless development mode is enabled`). TLS는 Envoy 앞단의 프록시에서 처리합니다.

## 3. policy 이미지 빌드

!!! warning "policy 이미지 직접 빌드"
    policy 이미지는 공개 레지스트리에 배포되어 있지 않습니다. 아래 명령으로 빌드한 뒤 이미지 이름을 `POLICY_IMAGE`에 입력합니다.

저장소 루트에서 실행합니다.

```yaml
{% include "../../.github/workflows/ci.yml" start="# docs:image:start" end="# docs:image:end" %}
```

빌드한 이미지는 로컬 Docker에 `ko.local/policy:latest`로 등록됩니다. 같은 호스트에서 실행한다면 `POLICY_IMAGE=ko.local/policy:latest`로 설정합니다. 다른 호스트에서 실행하려면 그 호스트가 접근할 수 있는 레지스트리에 이미지를 푸시합니다.

## 4. 실행

```bash
docker compose -f "$DEPLOY/compose.yaml" up -d
```

실행 순서는 다음과 같습니다.

1. `config`가 `.env`의 값으로 Envoy 설정과 Kratos 추가 설정을 생성하고 종료합니다.
2. `kratos-migrate`와 `hydra-migrate`가 데이터베이스 스키마를 생성하거나 갱신하고 종료합니다.
3. policy 서비스, Kratos, Hydra가 시작되고, Envoy는 policy 서비스가 연결을 받기 시작한 뒤에 요청을 받습니다.

!!! warning "설정 값 오류"
    값이 잘못되어 있으면 `config`나 `policy`가 원인을 한 줄 출력하고 종료하며, Envoy는 시작되지 않습니다. `docker compose -f "$DEPLOY/compose.yaml" logs config policy`로 원인을 확인하세요.

## 5. 동작 확인

`URL`에는 `AUTH_LISTEN`에 설정한 주소를 입력합니다. `ORIGIN_HEADER_NAME`을 설정했다면 두 번째 명령부터 `-H '<이름>: <값>'`을 추가해야 합니다.

```bash
URL=http://127.0.0.1:8080
curl -s -o /dev/null -w '%{http_code}\n' "$URL/healthz"
curl -s "$URL/.well-known/openid-configuration" | python3 -c 'import json,sys; print(json.load(sys.stdin)["issuer"])'
FLOW=$(curl -s -H 'Accept: application/json' "$URL/identity/self-service/registration/api" | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')
curl -s -H 'Content-Type: application/json' -H 'Accept: application/json' -d "{\"method\":\"password\",\"traits\":{\"email\":\"check-$(date +%s)@example.com\"},\"password\":\"$(openssl rand -base64 18)\"}" "$URL/identity/self-service/registration?flow=$FLOW" | python3 -c 'import json,sys; print(json.load(sys.stdin)["continue_with"][0]["action"])'
```

정상이라면 다음과 같이 출력됩니다. 둘째 줄은 `AUTH_PUBLIC_URL` 뒤에 `/`가 붙은 값입니다.

```text
200
https://auth.example.com/
show_verification_ui
```

회원 가입 직후에는 세션 토큰이 발급되지 않습니다. 메일로 받은 인증 코드를 제출한 뒤에 로그인할 수 있습니다.

## 종료

```bash
docker compose -f "$DEPLOY/compose.yaml" down
```

## 컨테이너 구성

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

??? note "kratos-migrate, kratos"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:kratos:start" end="# docs:kratos:end" %}
    ```

??? note "hydra-migrate, hydra"
    ```yaml
    {% include "../../deploy/compose.yaml" start="# docs:hydra:start" end="# docs:hydra:end" %}
    ```
