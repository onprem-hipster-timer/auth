# 버전 갱신

Envoy, Smokescreen, Kratos, Hydra의 버전은 `deploy/compose.yaml`과 `deploy/kubernetes/`의 `image:` 항목에 같은 값으로 지정되어 있습니다([Compose 서비스](../reference/containers.md#compose-서비스)). 버전을 올리려면 저장소를 최신 버전으로 받은 뒤 `deploy/`와 배포 디렉터리를 비교해 변경된 부분을 반영합니다.

```bash
diff -r deploy "$DEPLOY"
```

변경된 부분이 없으면 배포 디렉터리에만 있는 파일(`.env`, 만들어 둔 경우 `kratos/kratos.env`와 `hydra/hydra.env`)만 출력됩니다. `env.example`에 변수가 추가되었다면 `.env`에도 추가하세요. `.env`에 지원하지 않는 변수가 남아 있으면 `config`가 그 이름을 출력하고 종료합니다([지원하지 않는 변수](../reference/env.md#지원하지-않는-변수)). Kubernetes에서는 `kustomization.yaml`에서 직접 고친 `images`와 `components`도 출력되며, 이 부분은 그대로 둡니다. [예시 웹 서버](screens.md#예시-웹-서버)를 쓰고 있다면 `examples/screens/serve`와 `$DEPLOY/screens`도 같은 방법으로 비교합니다.

반영한 뒤 다시 실행합니다.

=== "Compose"

    ```bash
    docker compose -f "$DEPLOY/compose.yaml" up -d
    ```

=== "Kubernetes"

    ```bash
    kubectl apply -k "$DEPLOY"
    kubectl rollout status deployment/auth
    ```

`kratos-migrate`와 `hydra-migrate`가 실행될 때마다 데이터베이스 스키마를 해당 버전에 맞게 갱신합니다.

!!! warning "policy 이미지 동시 갱신"
    policy 이미지의 코드는 `deploy/`에 지정된 Smokescreen, Kratos, Hydra 버전을 기준으로 작성되어 있습니다. `deploy/`를 갱신할 때는 같은 커밋의 policy 이미지로 실행해야 합니다([3. 이미지](install.md#3-이미지)).
