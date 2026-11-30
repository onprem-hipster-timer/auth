# 요청 제한 저장소

요청 제한 규칙(`internal/policy/limit.go`)은 집계 키와 허용 횟수를 결정하고 결과를 응답으로 변환합니다. 집계 값의 저장은 `ratelimit.Store`(`internal/adapter/ratelimit/store.go`) 인터페이스가 담당합니다.

```go
{% include "../../internal/adapter/ratelimit/store.go" start="// docs:limit-store:start" end="// docs:limit-store:end" %}
```

현재 구현은 프로세스 메모리에 저장하는 `MemoryStore` 하나입니다. 여러 프로세스가 공유하는 저장소를 추가하려면 다음 순서로 진행합니다.

1. `ratelimit.Store`를 구현합니다. `Record`는 집계와 허용 여부 판정을 원자적으로 처리해야 합니다. 여러 프로세스가 같은 키로 동시에 호출하더라도 허용 횟수를 초과해 허용해서는 안 됩니다. 저장소에 접근할 수 없으면 오류를 반환합니다. 이 경우 policy 서비스는 요청을 Kratos로 전달하지 않고 502로 응답하며, 로그를 한 줄 남깁니다.
2. `internal/adapter/ratelimit/store_test.go`의 `testStoreContract`를 호출하는 테스트를 작성합니다. 새 저장소와, 저장소가 기준으로 삼는 시각을 이동시키는 함수를 인자로 전달합니다(`TestMemoryStoreContract` 참고). 동시 호출도 검증하므로 `-race` 옵션으로 실행하세요.
3. `internal/extproc/env.go`의 `ServerFromEnv`에서 `Rules.Counter`에 넣는 저장소를 교체합니다. 새 모듈을 사용한다면 [허용된 import](checks.md#허용된-import)에 추가해야 합니다.
