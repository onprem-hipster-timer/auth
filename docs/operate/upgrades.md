# 버전 올리기

Envoy, Kratos, Hydra의 버전은 템플릿 `deploy/compose.yaml`의 `image:` 줄입니다([템플릿의 컨테이너](running.md#템플릿의-컨테이너)). 이 저장소의 통합 테스트는 그 이미지로 돌므로, 버전을 올릴 때는 새 템플릿의 `deploy/`를 배포 디렉터리와 비교해 바뀐 줄을 옮깁니다.

```bash
diff -r deploy "$DEPLOY"
```

`.env`와 `env.example`의 차이는 채운 값입니다. `env.example`에 새 변수가 생겼으면 `.env`에도 넣습니다.

옮긴 뒤 `docker compose -f "$DEPLOY/compose.yaml" up -d`로 다시 띄웁니다. `kratos-migrate`와 `hydra-migrate`가 띄울 때마다 데이터베이스 스키마를 그 버전에 맞춥니다.

!!! warning "policy 이미지도 같은 커밋에서 만듭니다"
    policy 서비스는 템플릿의 Kratos 버전에 맞춘 코드입니다. 템플릿을 올리면 같은 커밋에서 policy 이미지를 다시 만들어 `POLICY_IMAGE`를 바꿉니다([3. policy 이미지 만들기](running.md#3-policy-이미지-만들기)).
