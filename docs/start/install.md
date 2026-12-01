# 설치

`deploy/` 디렉터리의 Docker Compose 파일로 Envoy, policy 서비스, Kratos, Hydra를 한 번에 실행합니다.

## 준비 사항

- Docker와 Docker Compose
- Go(policy 이미지 빌드에 사용). `go.mod`에 적힌 버전 이상이어야 합니다
- PostgreSQL 서버 하나와 그 안의 데이터베이스 둘(Kratos용, Hydra용). 두 서비스는 같은 데이터베이스를 함께 쓸 수 없습니다. 데이터베이스는 미리 만들어 두고, `DATABASE_URL`의 계정이 두 데이터베이스에 테이블을 만들 수 있어야 합니다

    ```sql
    CREATE DATABASE kratos;
    CREATE DATABASE hydra;
    ```

- Kratos가 메일을 보낼 SMTP 서버. `smtps://` 주소이거나, `smtp://` 주소라면 STARTTLS를 지원해야 합니다
- TLS를 처리할 앞단 프록시. Envoy는 평문 HTTP만 받습니다. 프록시는 `AUTH_PUBLIC_URL`의 호스트로 온 요청을 `AUTH_LISTEN`의 주소로 전달합니다([앞단 프록시 요구 사항](../features/proxy.md#앞단-프록시-요구-사항))
- 게스트 기능이나 메일 제출 훅을 사용한다면 해당 주소로 나가는 네트워크 연결([외부 호출](../reference/outbound.md))

!!! warning "데이터베이스와 SMTP 서버 주소"
    모든 컨테이너는 Envoy 컨테이너의 네트워크 네임스페이스를 공유합니다. `DATABASE_URL`이나 SMTP 주소에 `127.0.0.1`을 쓰면 호스트가 아니라 이 네임스페이스를 가리키므로, 컨테이너에서 접근할 수 있는 호스트 이름이나 주소를 지정해야 합니다.

    | 서버의 위치 | 지정할 주소 |
    | --- | --- |
    | 다른 호스트 | 그 호스트의 이름이나 주소 |
    | 같은 호스트 | 서버의 포트를 호스트에 열고, 호스트의 주소를 지정합니다. Docker Desktop에서는 `host.docker.internal`을 쓸 수 있습니다 |

## 1. 배포 파일 복사

저장소 루트에서 실행합니다. `DEPLOY`는 배포 파일을 둘 디렉터리입니다.

```bash
DEPLOY=../auth-deploy
cp -r deploy "$DEPLOY"
cp "$DEPLOY/env.example" "$DEPLOY/.env"
```

## 2. 값 설정

`$DEPLOY/.env`를 열어 값을 입력합니다. 필수 항목은 [설정 항목](../reference/env.md#설정-항목) 표의 "필수" 열에 표시되어 있고, 나머지는 필요한 기능만 설정합니다.

데이터베이스는 서버 주소(`DATABASE_URL`)를 한 번 적고, 데이터베이스 이름은 Kratos와 Hydra에 따로 지정합니다. 이름의 기본값은 `kratos`와 `hydra`입니다.

Kratos와 Hydra에 서로 다른 데이터베이스 계정을 지정하려면 `KRATOS_DATABASE_USER`, `KRATOS_DATABASE_PASSWORD`, `HYDRA_DATABASE_USER`, `HYDRA_DATABASE_PASSWORD` 네 항목을 모두 입력하고 `DATABASE_URL`에는 계정을 넣지 않습니다([데이터베이스 계정](../reference/env.md#데이터베이스-계정)).

앞단 프록시가 `X-Forwarded-For`에 클라이언트 주소를 덧붙인다면 `TRUSTED_PROXY_HOPS`에 그런 프록시의 수를 입력합니다. 프록시가 하나이면 1입니다([클라이언트 주소](../features/proxy.md#클라이언트-주소)).

`KRATOS_SMTP_URI`가 `smtp://` 주소이면 Kratos는 STARTTLS로 연결하며, 서버가 지원하지 않으면 메일을 보내지 않습니다. TLS 없이 받는 시험용 서버에는 주소 끝에 `?disable_starttls=true`를 붙입니다.

메일의 발신 주소와 이름은 `$DEPLOY/kratos/kratos.env`의 `COURIER_SMTP_FROM_ADDRESS`, `COURIER_SMTP_FROM_NAME`에 입력합니다. 입력하지 않으면 Kratos의 기본 주소(`no-reply@ory.kratos.sh`)로 발송합니다.

데이터베이스, 메일 서버, 앞단 프록시와의 연결에 대한 조건은 [네트워크 구성](../reference/containers.md#네트워크-구성)을 참고하세요.

세션이나 플로우의 유효 시간처럼 Kratos, Hydra의 설정을 바꾸려면 [설정 변경](../reference/ory.md#설정-변경)을 참고하세요.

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

저장소 루트에서 아래 CI 단계의 `run` 명령을 실행합니다.

```yaml
{% include "../../.github/workflows/ci.yml" start="# docs:image:start" end="# docs:image:end" %}
```

빌드한 이미지는 로컬 Docker에 `ko.local/policy:latest`로 등록됩니다. 같은 호스트에서 실행한다면 `POLICY_IMAGE=ko.local/policy:latest`로 설정합니다. 다른 호스트에서 실행하려면 그 호스트가 접근할 수 있는 레지스트리에 이미지를 푸시합니다.

## 4. 실행

```bash
docker compose -f "$DEPLOY/compose.yaml" up -d
```

실행 순서는 다음과 같습니다.

1. `config`가 `.env`의 값과 `kratos.env`, `hydra.env`를 검사하고, Envoy 설정과 Kratos, Hydra 추가 설정을 생성한 뒤 종료합니다.
2. `kratos-migrate`와 `hydra-migrate`가 데이터베이스 스키마를 생성하거나 갱신하고 종료합니다.
3. policy 서비스, 인가 서비스, Kratos, Hydra가 시작됩니다.
4. Envoy는 policy 서비스가 연결을 받기 시작한 뒤에 요청을 받습니다.

!!! warning "설정 값 오류"
    값이 잘못되어 있으면 `config`나 `policy`가 원인을 한 줄 출력하고 종료하며, Envoy는 시작되지 않습니다. `docker compose -f "$DEPLOY/compose.yaml" logs config policy`로 원인을 확인하세요.

## 5. 동작 확인

`URL`에는 `http://` 뒤에 `AUTH_LISTEN`의 주소를 입력합니다(`0.0.0.0`으로 설정했다면 `127.0.0.1`). `ORIGIN_HEADER_NAME`을 설정했다면 두 번째 명령부터 `-H '<이름>: <값>'`을 추가해야 합니다.

```bash
URL=http://127.0.0.1:8080
EMAIL=check-$(date +%s)@example.com
PASSWORD=$(openssl rand -base64 18)
curl -s -o /dev/null -w '%{http_code}\n' "$URL/healthz"
curl -s "$URL/.well-known/openid-configuration" | python3 -c 'import json,sys; print(json.load(sys.stdin)["issuer"])'
FLOW=$(curl -s -H 'Accept: application/json' "$URL/identity/self-service/registration/api" | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')
REGISTRATION=$(curl -s -H 'Content-Type: application/json' -H 'Accept: application/json' -d "{\"method\":\"password\",\"traits\":{\"email\":\"$EMAIL\"},\"password\":\"$PASSWORD\"}" "$URL/identity/self-service/registration?flow=$FLOW")
echo "$REGISTRATION" | python3 -c 'import json,sys; print(json.load(sys.stdin)["continue_with"][0]["action"])'
```

정상이라면 다음과 같이 출력됩니다. 둘째 줄은 `AUTH_PUBLIC_URL` 뒤에 `/`가 붙은 값입니다.

```text
200
https://auth.example.com/
show_verification_ui
```

이 명령은 Kratos의 API 플로우로 계정 생성까지만 확인합니다. 메일이 실제로 발송되었는지는 확인하지 않습니다. `$EMAIL` 주소로 인증 코드 메일이 오지 않으면 `docker compose -f "$DEPLOY/compose.yaml" logs kratos`에서 `Unable to dispatch message`를 찾아 원인을 확인하세요. 회원 가입 직후에는 로그인되지 않으며, 메일로 받은 인증 코드를 제출한 뒤에 로그인할 수 있습니다.

??? note "인증 코드 제출과 로그인 확인"
    위 명령을 실행한 셸에서 이어서 실행합니다. `CODE`에는 `$EMAIL` 주소로 받은 메일의 인증 코드 여섯 자리를 입력합니다.

    ```bash
    VERIFICATION_FLOW=$(echo "$REGISTRATION" | python3 -c 'import json,sys; print(json.load(sys.stdin)["continue_with"][0]["flow"]["id"])')
    curl -s -H 'Content-Type: application/json' -H 'Accept: application/json' -d "{\"method\":\"code\",\"code\":\"$CODE\"}" "$URL/identity/self-service/verification?flow=$VERIFICATION_FLOW" | python3 -c 'import json,sys; print(json.load(sys.stdin)["state"])'
    FLOW=$(curl -s -H 'Accept: application/json' "$URL/identity/self-service/login/api" | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')
    curl -s -H 'Content-Type: application/json' -H 'Accept: application/json' -d "{\"method\":\"password\",\"identifier\":\"$EMAIL\",\"password\":\"$PASSWORD\"}" "$URL/identity/self-service/login?flow=$FLOW" | python3 -c 'import json,sys; print("session_token" in json.load(sys.stdin))'
    ```

    정상이라면 `passed_challenge`와 `True`가 출력됩니다.

## 6. 로그인 연결

클라이언트가 로그인하려면 다음 세 가지가 필요합니다.

1. 로그인, 회원 가입, 이메일 인증, 계정 복구, 설정 변경, 오류 화면을 웹 서버에 올리고 각 주소를 `KRATOS_*_UI_URL`에, 화면의 출처를 `CORS_ALLOWED_ORIGINS`에 지정합니다. 순서는 [화면 배포](screens.md)에 있습니다.
2. 클라이언트를 등록합니다([클라이언트 등록](../integrate/registration.md)).
3. 사용자의 인가 화면이 필요한 클라이언트가 있다면 인가 화면도 올리고 그 주소를 `CONSENT_UI_URL`에 지정합니다([인가 화면](../features/consent.md#인가-화면)).

## 설정 변경

`.env`를 수정한 뒤 실행 명령을 다시 실행하면 변경된 값이 전체에 적용됩니다. 변경이 없으면 컨테이너를 다시 시작하지 않습니다.

```bash
docker compose -f "$DEPLOY/compose.yaml" run --rm config
docker compose -f "$DEPLOY/compose.yaml" up -d
```

첫 명령은 `.env`의 값이 올바른지 미리 확인합니다. 값이 올바르면 오류 메시지 없이 종료 코드 0으로 종료합니다. 실행 중인 서비스에는 영향을 주지 않으며, 값이 잘못되어 있으면 원인을 출력하고 종료 코드 1로 종료합니다. 데이터베이스나 SMTP 서버에 연결할 수 있는지는 확인하지 않습니다.

!!! danger "잘못된 값으로 실행"
    값이 잘못된 상태에서 `up -d`를 실행하면 `config`가 실패하고, 이미 중지된 Envoy, policy 서비스, Kratos, Hydra가 다시 시작되지 않습니다. 값을 고쳐 다시 실행할 때까지 서비스가 중단됩니다.

## 종료

```bash
docker compose -f "$DEPLOY/compose.yaml" down
```

`down` 뒤에는 생성된 설정 파일이 들어 있는 `config` 볼륨만 남습니다. 이 파일은 실행할 때마다 다시 생성되므로 이전 설정이 사용되지 않습니다. 볼륨까지 삭제하려면 `down -v`를 실행하세요.
