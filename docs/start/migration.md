# 기존 Kratos 이전

실행 중인 Kratos의 데이터베이스를 auth에 그대로 연결합니다. 계정 id, traits, 비밀번호, 소셜 로그인 연결, 세션, 계정 상태가 유지되며, Hydra가 발급하는 토큰의 `sub`는 기존 계정 id와 같습니다.

## 준비 사항

- `deploy/compose.yaml`의 Kratos와 같은 버전으로 실행 중인 기존 Kratos
- 기존 Kratos 데이터베이스의 백업
- 기존 Kratos의 `secrets.default`와 `secrets.cipher` 값
- Hydra의 인가 코드 Flow로 로그인하는 클라이언트([클라이언트 앱](../integrate/client.md))
- Hydra가 발급한 토큰을 검증하는 애플리케이션 서버([애플리케이션 서버](../integrate/server.md))

## 1. 기존 계정 확인

auth는 ASCII 문자만으로 된 로그인 식별자를 받습니다. 기존 데이터베이스에서 다음 쿼리로 그 밖의 식별자를 찾습니다.

```sql
select identifier from identity_credential_identifiers where identifier ~ '[^\x00-\x7F]';
```

!!! warning "ASCII가 아닌 식별자"
    결과에 나온 계정은 이전한 뒤 로그인과 계정 복구를 할 수 없습니다. 이전하기 전에 기존 Kratos에서 이메일 주소를 바꾸세요.

소셜 로그인으로 가입한 계정이 있는지는 다음 쿼리로 확인합니다.

```sql
select count(*) from identity_credentials c join identity_credential_types t on t.id = c.identity_credential_type_id where t.name = 'oidc';
```

결과가 0이 아니면 3단계에서 소셜 로그인을 설정합니다.

## 2. 값 설정

[설치](install.md)의 1, 2단계를 따르되 다음 항목은 기존 Kratos의 값을 입력합니다.

| 항목 | 입력할 값 |
| --- | --- |
| `KRATOS_DATABASE` | 기존 Kratos 데이터베이스의 이름 |
| `KRATOS_DATABASE_USER`, `KRATOS_DATABASE_PASSWORD` | 기존 Kratos가 쓰던 데이터베이스 계정 |
| `KRATOS_SECRETS_DEFAULT` | 기존 Kratos의 `secrets.default` |
| `KRATOS_SECRETS_CIPHER` | 기존 Kratos의 `secrets.cipher` |
| `KRATOS_GUEST_SCHEMA_ID` | 기존 게스트 identity schema의 id |

`KRATOS_SECRETS_DEFAULT`를 새 값으로 바꾸면 이전하기 전에 메일로 보낸 인증 코드와 복구 코드를 쓸 수 없습니다.

Hydra의 데이터베이스와 계정은 새로 만듭니다.

```sql
CREATE ROLE hydra LOGIN PASSWORD '...';
CREATE DATABASE hydra OWNER hydra;
```

메일의 발신 주소와 이름은 `$DEPLOY/kratos/kratos.env`에 입력합니다.

```
COURIER_SMTP_FROM_ADDRESS=no-reply@example.com
COURIER_SMTP_FROM_NAME=Example
```

## 3. 소셜 로그인 설정

기존 Kratos 설정의 `selfservice.methods.oidc` 항목을 `$DEPLOY/kratos/kratos.yml`에 옮기고, 클라이언트 비밀 값은 `$DEPLOY/kratos/kratos.env`에 입력합니다. 제공자의 `id`는 기존 값을 그대로 씁니다.

제공자의 콘솔에는 다음 주소를 리디렉션 주소로 등록합니다. `<id>`는 제공자의 `id`입니다.

```
<AUTH_PUBLIC_URL>/identity/self-service/methods/oidc/callback/<id>
```

## 4. 전환

기존 Kratos와 auth는 같은 데이터베이스에서 함께 실행할 수 있습니다. `kratos-migrate`는 같은 버전의 데이터베이스를 바꾸지 않으며, 한쪽에서 만든 세션과 플로우는 다른 쪽에서도 유효합니다.

| 순서 | 작업 | 결과 |
| --- | --- | --- |
| 1 | `docker compose -f "$DEPLOY/compose.yaml" up -d`로 auth 시작 | 기존 Kratos와 auth가 함께 요청을 받습니다 |
| 2 | [클라이언트 등록](../integrate/registration.md) | Hydra가 토큰을 발급합니다 |
| 3 | 애플리케이션 서버가 기존 발급자와 Hydra의 토큰을 모두 받도록 설정 | 기존 클라이언트와 새 클라이언트가 함께 동작합니다 |
| 4 | Hydra의 인가 코드 Flow를 쓰는 클라이언트 배포 | 사용자가 새 클라이언트로 옮겨 갑니다 |
| 5 | 애플리케이션 서버에서 기존 발급자 제거, 기존 Kratos와 그 메일 발송 작업 종료 | auth만 요청을 받습니다 |

애플리케이션 서버가 발급자를 하나만 받는다면 3단계와 5단계를 한 번에 진행합니다. 기존 Kratos를 종료하고 애플리케이션 서버의 발급자를 Hydra로 바꾸면, 기존 클라이언트는 그때부터 토큰을 새로 받을 수 없고 사용자는 새 클라이언트에서 다시 로그인합니다.

## 5. 동작 확인

| 확인 | 기대 결과 |
| --- | --- |
| 기존 계정의 비밀번호로 로그인 | 로그인되고 계정 id가 기존과 같습니다 |
| 로그인 뒤 받은 액세스 토큰 | `sub`가 기존 계정 id입니다 |
| 기존 계정의 계정 복구 | 복구 코드 메일이 설정한 발신 주소로 옵니다 |
| 소셜 로그인 | 기존 계정 id로 로그인됩니다 |
| 애플리케이션 서버의 관리 API 호출 | [관리 API](../features/admin-api.md)의 주소로 계정 생성과 삭제가 됩니다 |

## 되돌리기

auth를 종료하고 기존 Kratos를 같은 데이터베이스로 다시 시작합니다. auth에서 바꾼 비밀번호, 마친 이메일 인증, 만든 계정은 기존 Kratos에서도 그대로 유효합니다.

```bash
docker compose -f "$DEPLOY/compose.yaml" down
```
