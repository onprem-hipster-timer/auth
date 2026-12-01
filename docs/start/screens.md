# 화면 배포

로그인, 회원 가입, 이메일 인증, 계정 복구, 설정 변경, 오류, 승인 화면을 웹 서버에 올리고 auth에 연결합니다. 저장소의 `examples/screens/`에 있는 예시 화면을 그대로 올리는 순서이며, 직접 만든 화면도 3단계부터 같습니다.

## 준비 사항

- [설치](install.md)를 마친 auth
- 정적 파일을 제공하는 웹 서버. 화면의 주소는 다음 조건을 충족해야 합니다

| 조건 | 내용 |
| --- | --- |
| 주소 | https 주소 |
| 사이트 | `AUTH_PUBLIC_URL`과 같은 사이트(등록 도메인이 같은 주소). 예를 들어 auth가 `auth.example.com`이면 화면은 `app.example.com` |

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

화면의 주소와 출처를 auth의 `$DEPLOY/.env`에 입력합니다. `DEPLOY`는 [설치](install.md#1-배포-파일-복사)에서 정한 배포 디렉터리, `APP`은 `SCREENS` 디렉터리가 제공되는 주소, `ORIGIN`은 그 주소의 출처(경로를 뺀 부분)입니다. 화면과 설정 항목의 대응은 [화면과 설정](../integrate/login-ui.md#화면과-설정)에 있습니다.

```bash
DEPLOY=../auth-deploy
APP=https://app.example.com/auth
ORIGIN=https://app.example.com
sed -i "s|^KRATOS_LOGIN_UI_URL=.*|KRATOS_LOGIN_UI_URL=$APP/login.html|" "$DEPLOY/.env"
sed -i "s|^KRATOS_REGISTRATION_UI_URL=.*|KRATOS_REGISTRATION_UI_URL=$APP/registration.html|" "$DEPLOY/.env"
sed -i "s|^KRATOS_VERIFICATION_UI_URL=.*|KRATOS_VERIFICATION_UI_URL=$APP/verification.html|" "$DEPLOY/.env"
sed -i "s|^KRATOS_RECOVERY_UI_URL=.*|KRATOS_RECOVERY_UI_URL=$APP/recovery.html|" "$DEPLOY/.env"
sed -i "s|^KRATOS_SETTINGS_UI_URL=.*|KRATOS_SETTINGS_UI_URL=$APP/settings.html|" "$DEPLOY/.env"
sed -i "s|^KRATOS_ERROR_UI_URL=.*|KRATOS_ERROR_UI_URL=$APP/error.html|" "$DEPLOY/.env"
sed -i "s|^CONSENT_UI_URL=.*|CONSENT_UI_URL=$APP/consent.html|" "$DEPLOY/.env"
sed -i "s|^CORS_ALLOWED_ORIGINS=.*|CORS_ALLOWED_ORIGINS=$ORIGIN|" "$DEPLOY/.env"
```

!!! warning "CORS_ALLOWED_ORIGINS"
    화면과 auth는 같은 사이트라도 호스트가 다르면 출처가 다릅니다. 화면의 출처를 `CORS_ALLOWED_ORIGINS`에 지정하지 않으면 화면의 요청이 브라우저에서 차단됩니다.

## 4. 적용

```bash
docker compose -f "$DEPLOY/compose.yaml" run --rm config
docker compose -f "$DEPLOY/compose.yaml" up -d
```

첫 명령은 값이 올바른지 미리 확인하며, 올바르면 아무것도 출력하지 않습니다([설정 변경](install.md#설정-변경)).

## 5. 동작 확인

확인에 쓸 클라이언트를 등록합니다. `--redirect-uri`에는 화면과 같은 호스트의 주소를 지정합니다. 그 주소에 페이지가 없어도 됩니다.

```bash
docker compose -f "$DEPLOY/compose.yaml" exec hydra hydra create client -e http://127.0.0.1:4445 \
  --name "화면 확인" --grant-type authorization_code,refresh_token --response-type code \
  --scope openid,offline_access --redirect-uri "$ORIGIN/callback" \
  --token-endpoint-auth-method none --skip-consent --format json
```

출력의 `client_id`로 인가 요청 주소를 만듭니다. `AUTH`는 2단계에서 입력한 auth의 주소입니다.

```bash
AUTH=https://auth.example.com
CLIENT_ID=<client_id>
CHALLENGE=$(openssl rand -hex 32 | tr -d '\n' | openssl dgst -sha256 -binary | openssl base64 -A | tr '+/' '-_' | tr -d '=')
LOGIN="$AUTH/oauth2/auth?client_id=$CLIENT_ID&redirect_uri=$ORIGIN/callback&response_type=code&scope=openid&state=$(openssl rand -hex 8)&code_challenge=$CHALLENGE&code_challenge_method=S256"
curl -s -o /dev/null -w '%{http_code} %{redirect_url}\n' "$LOGIN"
```

정상이라면 로그인 화면 주소에 `login_challenge`가 붙어 출력됩니다.

```text
302 https://app.example.com/auth/login.html?login_challenge=...
```

이 명령은 Hydra가 브라우저를 로그인 화면으로 보내는 것까지만 확인합니다. 화면의 동작은 브라우저에서 `echo "$LOGIN"`으로 출력한 주소를 열어 확인합니다.

| 확인할 것 | 정상 |
| --- | --- |
| 로그인 화면의 회원 가입 링크로 가입 | 인증 코드 메일이 오고, 코드를 입력하면 인증을 마쳤다는 안내와 로그인 링크가 표시됩니다 |
| 로그인 | 브라우저가 `redirect_uri`로 이동하고 주소에 `code`가 붙어 있습니다 |
| 로그인 화면의 비밀번호 찾기 | 복구 코드 메일이 오고, 코드를 입력하면 새 비밀번호를 입력하는 화면이 열립니다 |

승인 화면은 `--skip-consent`를 빼고 등록한 클라이언트([외부 클라이언트](../features/clients.md#클라이언트-등록))의 `client_id`로 같은 주소를 만들어 확인합니다. 로그인하면 승인 화면이 열리고, 허용하면 주소에 `code`가 붙어 돌아옵니다.

화면에 "요청을 처리하지 못했습니다"만 표시되거나 요청이 실패하면 브라우저의 개발자 도구에서 차단된 요청을 확인합니다. CORS 오류는 3단계의 `CORS_ALLOWED_ORIGINS`를, `Content-Security-Policy` 오류는 2단계의 주소를 확인하세요.

## 화면 변경

화면 파일을 고친 뒤에는 `SCREENS`의 파일만 바꾸면 되며 auth를 다시 실행하지 않습니다. 화면의 주소가 바뀌면 3단계와 4단계를 다시 진행합니다.

## 로컬에서 실행

예시 화면을 실제 Kratos, Hydra와 함께 실행해 인가 요청부터 토큰 발급까지 확인할 수 있습니다. 저장소 루트에서 실행합니다. 처음 실행할 때는 Go 이미지를 받아 저장소의 소스를 빌드하므로 몇 분이 걸립니다.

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

두 번째 명령은 토큰을 받을 때까지 종료하지 않고 기다립니다. `<client_id>`와 `<client_secret>`에는 첫 번째 명령이 출력한 값을 입력합니다. 브라우저에서 `http://127.0.0.1:4446/`을 열어 "Authorize Application"을 누르면 로그인 화면으로 이동합니다. 회원 가입 링크로 계정을 만들고, 메일의 인증 코드를 입력한 뒤 로그인하면 승인 화면을 거쳐 토큰이 표시됩니다.

```bash
docker compose -f examples/screens/try/compose.yaml down --volumes
```

!!! warning "시험용 구성"
    이 구성은 Hydra를 개발 모드(`--dev`)로 실행하고 Kratos와 Hydra의 데이터를 메모리에 저장합니다. 운영에는 사용하지 마세요.
