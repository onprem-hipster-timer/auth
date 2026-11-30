# 버전 갱신

Envoy, Kratos, Hydra의 버전은 `deploy/compose.yaml`의 `image:` 항목에 지정되어 있습니다([Compose 서비스](../reference/containers.md#compose-서비스)). 버전을 올리려면 저장소를 최신 버전으로 받은 뒤 `deploy/`와 배포 디렉터리를 비교해 변경된 부분을 반영합니다.

```bash
diff -r deploy "$DEPLOY"
```

변경된 부분이 없으면 배포 디렉터리에만 있는 파일(`.env`, 만들어 둔 경우 `kratos/kratos.env`와 `hydra/hydra.env`)만 출력됩니다. `env.example`에 변수가 추가되었다면 `.env`에도 추가하세요.

반영한 뒤 `docker compose -f "$DEPLOY/compose.yaml" up -d`로 다시 실행합니다. `kratos-migrate`와 `hydra-migrate`가 실행될 때마다 데이터베이스 스키마를 해당 버전에 맞게 갱신합니다.

!!! warning "policy 이미지 동시 갱신"
    policy 서비스의 코드는 `deploy/compose.yaml`에 지정된 Kratos 버전을 기준으로 작성되어 있습니다. `deploy/`를 갱신할 때는 같은 커밋에서 policy 이미지를 다시 빌드한 뒤 `up -d`를 실행해야 합니다([3. policy 이미지 빌드](install.md#3-policy-이미지-빌드)).
