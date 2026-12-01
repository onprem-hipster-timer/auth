# 데이터 정리

Kratos와 Hydra는 만료된 세션, 플로우, 토큰의 행을 데이터베이스에 남겨 둡니다. `kratos-cleanup`과 `hydra-janitor`가 이 행을 지우고 종료합니다.

## 준비 사항

- [설치](install.md)를 마치고 실행 중인 auth
- 데이터베이스 백업

!!! warning "되돌릴 수 없는 삭제"
    지운 행은 복구할 수 없습니다. 처음 실행하기 전에 Kratos와 Hydra의 데이터베이스를 백업하세요.

## 실행

=== "Compose"

    ```bash
    docker compose -f "$DEPLOY/compose.yaml" run --rm --no-deps hydra-janitor
    docker compose -f "$DEPLOY/compose.yaml" run --rm --no-deps kratos-cleanup
    ```

    두 서비스는 `up -d`로는 실행되지 않습니다.

=== "Kubernetes"

    `$DEPLOY/kustomization.yaml`의 `components`에 `kubernetes/cleanup`을 넣고 적용합니다. 두 줄은 파일에 주석으로 들어 있습니다. CronJob `hydra-janitor`와 `kratos-cleanup`이 만들어져 [주기](#주기)에 따라 실행됩니다.

    ```yaml
    components:
    - kubernetes/cleanup
    ```

    ```bash
    kubectl apply -k "$DEPLOY"
    ```

    바로 실행하려면 CronJob에서 Job을 만듭니다.

    ```bash
    kubectl create job --from=cronjob/hydra-janitor hydra-janitor-now
    kubectl create job --from=cronjob/kratos-cleanup kratos-cleanup-now
    kubectl wait --for=condition=complete --timeout=10m job/hydra-janitor-now job/kratos-cleanup-now
    kubectl delete job hydra-janitor-now kratos-cleanup-now
    ```

실행 중인 Kratos, Hydra와 같은 설정과 유효 시간을 읽으며, 서비스를 멈추지 않고 실행합니다.

| 서비스 | 걸리는 시간 | 종료 코드 |
| --- | --- | --- |
| `hydra-janitor` | 1초 안팎 | 성공 0, 실패 1 |
| `kratos-cleanup` | 10초 안팎 | 성공 0, 실패 1 |

데이터베이스에 연결할 수 없으면 약 5분 동안 다시 시도한 뒤 1로 종료합니다.

## 삭제 대상과 보존 대상

| 서비스 | 대상 | 삭제 | 보존 |
| --- | --- | --- | --- |
| `kratos-cleanup` | 세션 | 만료된 세션 | 유효한 세션 |
| `kratos-cleanup` | 로그인, 회원 가입, 계정 복구, 설정 변경, 이메일 인증 플로우 | 유효 시간이 지난 플로우 | 진행 중인 플로우 |
| `hydra-janitor` | 액세스 토큰 | 유효 시간이 지난 토큰 | 유효한 토큰 |
| `hydra-janitor` | 리프레시 토큰 | 발급 후 유효 시간이 지난 토큰. 이미 사용한 토큰도 이 시간이 지나야 지웁니다 | 유효 시간 안의 토큰 |

계정, 자격 증명, 클라이언트, 서명 키는 지우지 않습니다. Hydra의 로그인 기록(`hydra_oauth2_flow`, `hydra_oauth2_code`, `hydra_oauth2_authentication_session`)과 Kratos의 메일 발송 기록도 남습니다.

## 주기

한 번 실행할 때 `kratos-cleanup`은 표마다, `hydra-janitor`는 종류마다 최대 10000행을 지웁니다. 남은 행은 다음 실행에서 지웁니다.

=== "Compose"

    한 시간마다 실행하는 cron 항목은 다음과 같습니다. `/srv/auth`는 배포 디렉터리로 바꿉니다.

    ```
    7 * * * * docker compose -f /srv/auth/compose.yaml run --rm --no-deps hydra-janitor && docker compose -f /srv/auth/compose.yaml run --rm --no-deps kratos-cleanup
    ```

=== "Kubernetes"

    두 CronJob은 매시 7분에 실행됩니다. 주기는 `$DEPLOY/kubernetes/cleanup/`에 있는 두 파일의 `schedule`에서 바꿉니다.

`kratos-cleanup`이 한 번에 지우는 행 수와 표 사이에 쉬는 시간은 `kratos/kratos.env`에서 바꿉니다.

```
DATABASE_CLEANUP_BATCH_SIZE=10000
DATABASE_CLEANUP_SLEEP_TABLES=1s
```

## 참조

- [Ory Hydra: janitor](https://www.ory.com/docs/hydra/cli/hydra-janitor)
- [Ory Kratos: cleanup sql](https://www.ory.com/docs/kratos/cli/kratos-cleanup-sql)
