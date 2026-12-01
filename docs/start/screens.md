# 화면 배포

로그인, 회원 가입, 이메일 인증, 계정 복구, 설정 변경, 오류, 인가 화면을 웹 서버에 올리고 auth에 연결합니다. 저장소의 `examples/screens/`에 있는 예시 화면을 그대로 올리는 순서이며, 직접 만든 화면도 3단계부터 같습니다.

## 준비 사항

- [설치](install.md)를 마친 auth
- 정적 파일을 제공하는 웹 서버. 화면의 주소는 다음 조건을 충족해야 합니다

| 조건 | 내용 |
| --- | --- |
| 주소 | https 주소 |
| 사이트 | `AUTH_PUBLIC_URL`과 같은 사이트(등록 도메인이 같은 주소). 예를 들어 auth가 `auth.example.com`이면 화면은 `app.example.com` |
| 파일 형식 | `.js` 파일을 `text/javascript`로 제공합니다. 화면의 스크립트는 JavaScript 모듈입니다 |
| 응답 헤더 | 화면의 응답에 `Content-Security-Policy: frame-ancestors 'none'` 또는 `X-Frame-Options: DENY`를 붙입니다([보안](../integrate/screens/common.md#보안)) |

웹 서버가 없다면 저장소의 구성으로 이 조건을 충족하는 웹 서버를 auth와 함께 실행할 수 있습니다([예시 웹 서버](#예시-웹-서버)).

Kratos의 세션 쿠키는 `Secure`, `HttpOnly`, `SameSite=Lax`이고 auth 호스트에 설정되므로, 사이트가 다른 화면은 쿠키를 주고받을 수 없습니다.

## 1. 화면 파일 복사

저장소 루트에서 실행합니다. `SCREENS`는 웹 서버가 제공하는 디렉터리입니다.

```bash
SCREENS=/var/www/app/auth
mkdir -p "$SCREENS"
cp examples/screens/*.html examples/screens/*.js examples/screens/*.css "$SCREENS/"
```

## 2. auth 주소 입력

화면이 요청할 auth의 주소를 `config.js`와 각 HTML의 `Content-Security-Policy`(`connect-src`)에 입력합니다. `AUTH`에는 `AUTH_PUBLIC_URL`의 값을 끝의 슬래시 없이 입력합니다.

```bash
AUTH=https://auth.example.com
sed -i "s|http://localhost:8080|$AUTH|" "$SCREENS/config.js" "$SCREENS"/*.html
```

## 3. 화면 주소 설정

auth의 배포 디렉터리([설치](install.md#1-배포-파일-복사)의 `DEPLOY`)에 있는 `.env`를 열어 화면의 주소와 출처를 입력합니다. 화면을 `https://app.example.com/auth/`에서 제공하는 경우의 값입니다.

```bash
KRATOS_LOGIN_UI_URL=https://app.example.com/auth/login.html
KRATOS_REGISTRATION_UI_URL=https://app.example.com/auth/registration.html
KRATOS_VERIFICATION_UI_URL=https://app.example.com/auth/verification.html
KRATOS_RECOVERY_UI_URL=https://app.example.com/auth/recovery.html
KRATOS_SETTINGS_UI_URL=https://app.example.com/auth/settings.html
KRATOS_ERROR_UI_URL=https://app.example.com/auth/error.html
CONSENT_UI_URL=https://app.example.com/auth/consent.html
CORS_ALLOWED_ORIGINS=https://app.example.com
```

`CORS_ALLOWED_ORIGINS`에는 화면 주소에서 경로를 뺀 출처를 입력합니다. 화면과 설정 항목의 대응은 [화면과 설정](../integrate/screens/index.md#화면과-설정)에 있습니다.

!!! warning "CORS_ALLOWED_ORIGINS"
    화면과 auth는 같은 사이트라도 호스트가 다르면 출처가 다릅니다. 화면의 출처를 `CORS_ALLOWED_ORIGINS`에 지정하지 않으면 화면의 요청이 브라우저에서 차단됩니다.

## 4. 적용

=== "Compose"

    ```bash
    DEPLOY=../auth-deploy
    docker compose -f "$DEPLOY/compose.yaml" run --rm config
    docker compose -f "$DEPLOY/compose.yaml" up -d
    ```

    첫 명령은 값이 올바른지 미리 확인하며, 올바르면 오류 메시지 없이 종료 코드 0으로 종료합니다([설정 변경](install.md#설정-변경)).

=== "Kubernetes"

    ```bash
    DEPLOY=../auth-deploy
    kubectl apply -k "$DEPLOY"
    kubectl rollout status deployment/auth
    ```

## 5. 동작 확인

확인에 쓸 클라이언트를 등록합니다. 아래의 `hydra` 명령은 실행 중인 Hydra 컨테이너에서 실행하는 셸 함수이며, 먼저 정의합니다.

=== "Compose"

    ```bash
    hydra() { docker compose -f "$DEPLOY/compose.yaml" exec hydra hydra "$@"; }
    ```

=== "Kubernetes"

    ```bash
    hydra() { kubectl exec deployment/auth -c hydra -- hydra "$@"; }
    ```

`--redirect-uri`에는 화면과 같은 호스트의 주소를 지정합니다. 그 주소에 페이지가 없어도 됩니다.

```bash
hydra create client -e http://127.0.0.1:4445 \
  --name "화면 확인" --grant-type authorization_code,refresh_token --response-type code \
  --scope openid,offline_access --redirect-uri https://app.example.com/callback \
  --token-endpoint-auth-method none --skip-consent --format json
```

출력의 `client_id`로 인가 요청 주소를 만듭니다. `AUTH`는 2단계에서 입력한 auth의 주소입니다.

```bash
AUTH=https://auth.example.com
ORIGIN=https://app.example.com
CLIENT_ID=<client_id>
CHALLENGE=$(openssl rand -hex 32 | tr -d '\n' | openssl dgst -sha256 -binary | openssl base64 -A | tr '+/' '-_' | tr -d '=')
LOGIN="$AUTH/oauth2/auth?client_id=$CLIENT_ID&redirect_uri=$ORIGIN/callback&response_type=code&scope=openid&state=$(openssl rand -hex 8)&code_challenge=$CHALLENGE&code_challenge_method=S256"
curl -s -o /dev/null -w '%{http_code} %{redirect_url}\n' "$LOGIN"
```

이 명령은 `AUTH_PUBLIC_URL`에 접속할 수 있는 곳에서 실행합니다. 정상이라면 로그인 화면 주소에 `login_challenge`가 붙어 출력됩니다.

```text
302 https://app.example.com/auth/login.html?login_challenge=...
```

이 명령은 Hydra가 브라우저를 로그인 화면으로 보내는 것까지만 확인합니다. 화면의 동작은 브라우저에서 `echo "$LOGIN"`으로 출력한 주소를 열어 확인합니다.

| 확인할 것 | 정상 |
| --- | --- |
| 로그인 화면의 회원 가입 링크로 가입 | 인증 코드 메일이 오고, 코드를 입력하면 인증을 마쳤다는 안내와 로그인 링크가 표시됩니다 |
| 로그인 | 브라우저가 `redirect_uri`로 이동하고 주소에 `code`가 붙어 있습니다 |
| 로그인 화면의 비밀번호 찾기 | 복구 코드 메일이 오고, 코드를 입력하면 새 비밀번호를 입력하는 화면이 열립니다 |

인가 화면은 `--skip-consent` 없이 등록한 클라이언트로 확인합니다. 출력의 `client_id`를 `CLIENT_ID`에 넣어 위와 같은 주소를 만들고 브라우저에서 엽니다. 로그인하면 인가 화면이 열리고, 계속하기를 누르면 주소에 `code`가 붙어 돌아옵니다.

```bash
hydra create client -e http://127.0.0.1:4445 \
  --name "인가 화면 확인" --grant-type authorization_code,refresh_token --response-type code \
  --scope openid,offline_access --redirect-uri https://app.example.com/callback \
  --token-endpoint-auth-method client_secret_basic --format json
```

화면에 "요청을 처리하지 못했습니다"만 표시되거나 요청이 실패하면 브라우저의 개발자 도구에서 차단된 요청을 확인합니다. CORS 오류는 3단계의 `CORS_ALLOWED_ORIGINS`를, `Content-Security-Policy` 오류는 2단계의 주소를 확인하세요.

## 화면 변경

화면 파일을 고친 뒤에는 `SCREENS`의 파일만 바꾸면 되며 auth를 다시 실행하지 않습니다. 화면의 주소가 바뀌면 3단계와 4단계를 다시 진행합니다.

## 예시 웹 서버

`examples/screens/serve/`는 화면 파일을 [준비 사항](#준비-사항)의 파일 형식과 응답 헤더로 제공하는 웹 서버(nginx)를 auth와 함께 실행하는 구성입니다. 화면의 주소는 `https://<화면 호스트>/auth/<파일>`이 됩니다. TLS와 화면 호스트로 온 요청의 전달은 앞단 프록시가 맡습니다.

구성을 배포 디렉터리의 `screens/`로 복사합니다. 저장소 루트에서 실행합니다.

```bash
cp -r examples/screens/serve "$DEPLOY/screens"
```

[1단계](#1-화면-파일-복사)와 [2단계](#2-auth-주소-입력)를 `SCREENS="$DEPLOY/screens/html"`로 진행합니다. [3단계](#3-화면-주소-설정)의 값은 `$DEPLOY/screens/screens.env.example`에 있으며, `app.example.com`을 화면 호스트로 바꿔 `.env`에 입력합니다.

=== "Compose"

    웹 서버가 요청을 받을 호스트의 주소와 포트를 `$DEPLOY/screens/.env`에 입력합니다.

    ```bash
    cp "$DEPLOY/screens/env.example" "$DEPLOY/screens/.env"
    ```

    ```bash
    SCREENS_LISTEN=127.0.0.1:8088
    ```

    웹 서버는 auth와 따로 실행하고 종료합니다.

    ```bash
    docker compose -f "$DEPLOY/screens/compose.yaml" up -d
    ```

    앞단 프록시는 화면 호스트로 온 요청을 `SCREENS_LISTEN`의 주소로 전달합니다. 화면 파일을 고친 뒤에는 `screens/html/`의 파일만 바꾸면 됩니다.

=== "Kubernetes"

    `$DEPLOY/kustomization.yaml`의 `components`에 `screens`를 넣습니다. `components` 줄은 파일에 주석으로 들어 있습니다.

    ```yaml
    components:
    - screens
    ```

    ```bash
    kubectl apply -k "$DEPLOY"
    kubectl rollout status deployment/screens
    ```

    앞단 프록시는 화면 호스트로 온 요청을 Service `screens`의 8080 포트로 전달합니다. 화면 파일을 고친 뒤에는 위 명령을 다시 실행합니다.

## 로컬에서 실행

예시 화면을 실제 Kratos, Hydra와 함께 실행해 인가 요청부터 토큰 발급까지 확인할 수 있습니다. Docker Compose로 실행하며, 저장소 루트에서 실행합니다. 처음 실행할 때는 Go 이미지를 받아 저장소의 소스를 빌드하므로 몇 분이 걸립니다.

```bash
docker compose -f examples/screens/try/compose.yaml up -d --wait
```

| 주소 | 내용 |
| --- | --- |
| `http://localhost:8088/` | 예시 화면 |
| `http://localhost:8080` | auth(`AUTH_PUBLIC_URL`) |
| `http://localhost:8025` | Kratos가 보낸 메일(인증 코드, 복구 코드) |

클라이언트를 등록하고 인가 요청을 시작합니다.

```bash
docker compose -f examples/screens/try/compose.yaml exec hydra hydra create client -e http://127.0.0.1:4445 \
  --name "외부 클라이언트" --grant-type authorization_code,refresh_token --response-type code \
  --scope openid,offline_access --redirect-uri http://127.0.0.1:4446/callback \
  --token-endpoint-auth-method client_secret_basic --format json

docker compose -f examples/screens/try/compose.yaml exec hydra hydra perform authorization-code \
  -e http://localhost:8080 --client-id <client_id> --client-secret <client_secret> \
  --scope openid,offline_access --no-open
```

두 번째 명령은 토큰을 받을 때까지 종료하지 않고 기다립니다. `<client_id>`와 `<client_secret>`에는 첫 번째 명령이 출력한 값을 입력합니다. 브라우저에서 `http://127.0.0.1:4446/`을 열어 인가를 시작하는 링크를 누르면 로그인 화면으로 이동합니다. 회원 가입 링크로 계정을 만들고, 메일의 인증 코드를 입력한 뒤 로그인하면 인가 화면을 거쳐 토큰이 표시됩니다.

```bash
docker compose -f examples/screens/try/compose.yaml down --volumes
```

!!! warning "시험용 구성"
    이 구성은 Hydra를 개발 모드(`--dev`)로 실행하고 Kratos와 Hydra의 데이터를 메모리에 저장합니다. 운영에는 사용하지 마세요.
