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

`$DEPLOY/.env`를 열어 값을 입력합니다. 각 항목의 설명은 [설정 항목](configuration.md#설정-항목)을 참고하세요.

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

`kratos-migrate`와 `hydra-migrate`가 데이터베이스 스키마를 먼저 생성하거나 갱신하고, 완료되면 Kratos와 Hydra가 시작됩니다.

## 5. 동작 확인

`URL`에는 `AUTH_LISTEN`에 설정한 주소를 입력합니다. 아래 명령은 Hydra discovery 문서의 issuer를 출력하고, 회원 가입과 로그인 응답에 세션 토큰이 있는지 확인합니다.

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

정상이라면 다음과 같이 출력됩니다. 첫 줄은 `AUTH_PUBLIC_URL` 뒤에 `/`가 붙은 값입니다.

```text
https://auth.example.com/
True
True
```

## 종료

```bash
docker compose -f "$DEPLOY/compose.yaml" down
```

## 컨테이너 구성

`deploy/compose.yaml`에 정의된 서비스입니다.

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

Kratos와 Hydra의 관리 API는 같은 네트워크 네임스페이스 안에서만 접근할 수 있습니다. 게스트 계정을 생성하는 애플리케이션은 이 네임스페이스 안에서 Kratos 관리 API(`/admin/identities`)를 호출해야 합니다.
