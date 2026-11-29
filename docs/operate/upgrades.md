# 버전 갱신

Envoy, Kratos, Hydra의 버전은 `deploy/compose.yaml`의 `image:` 줄입니다([컨테이너 구성](running.md#컨테이너-구성)). 버전을 올릴 때는 새 버전 저장소의 `deploy/`를 배포 디렉터리와 비교해 바뀐 줄을 옮깁니다.

```bash
diff -r deploy "$DEPLOY"
```

바뀐 것이 없으면 배포 디렉터리에만 있는 `.env` 한 줄이 나옵니다. `env.example`이 바뀌었으면 새 변수를 `.env`에도 넣습니다.

옮긴 뒤 `docker compose -f "$DEPLOY/compose.yaml" up -d`로 다시 띄웁니다. `kratos-migrate`와 `hydra-migrate`가 띄울 때마다 데이터베이스 스키마를 그 버전에 맞춥니다.

!!! warning "policy 이미지 함께 갱신"
    policy 서비스는 `deploy/compose.yaml`의 Kratos 버전에 맞춘 코드입니다. `deploy/`를 옮기면 같은 커밋에서 policy 이미지를 다시 만들어 `POLICY_IMAGE`를 바꿉니다([3. policy 이미지 빌드](running.md#3-policy-이미지-빌드)).
