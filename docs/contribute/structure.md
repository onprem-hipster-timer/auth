# 저장소 구조

## 디렉터리

{%
   include-markdown "../../README.md"
   start="<!-- structure:start -->"
   end="<!-- structure:end -->"
%}

각 프로세스의 역할과 요청 처리 과정은 [구성과 요청 경로](../operate/architecture.md)를 참고하세요.

## 요청 제한 저장소

`SubmitLimiter`(`limit.go`)는 집계 키와 허용 횟수를 결정하고 결과를 응답으로 변환합니다. 집계 값의 저장은 `LimitStore`(`limit_store.go`) 인터페이스가 담당합니다.

```go
{% include "../../internal/policy/limit_store.go" start="// docs:limit-store:start" end="// docs:limit-store:end" %}
```

현재 구현은 프로세스 메모리에 저장하는 `MemoryLimitStore` 하나입니다. 여러 프로세스가 공유하는 저장소를 추가하려면 다음 순서로 진행합니다.

1. `LimitStore`를 구현합니다. `Record`는 집계와 허용 여부 판정을 원자적으로 처리해야 합니다. 여러 프로세스가 같은 키로 동시에 호출하더라도 허용 횟수를 초과해 허용해서는 안 됩니다. 저장소에 접근할 수 없으면 오류를 반환합니다. 이 경우 policy 서비스는 요청을 Kratos로 전달하지 않고 [검사 순서](../operate/limits.md#검사-순서) 표의 요청 제한 단계에 정의된 응답을 반환하며, 로그를 한 줄 남깁니다.
2. `limit_store_test.go`의 `testLimitStoreContract`를 호출하는 테스트를 작성합니다. 새 저장소와, 저장소가 기준으로 삼는 시각을 이동시키는 함수를 인자로 전달합니다(`TestMemoryLimitStoreContract` 참고). 동시 호출도 검증하므로 `-race` 옵션으로 실행하세요.
3. `cmd/policy/main.go`에서 `policy.NewSubmitLimiter`에 전달하는 저장소를 교체합니다. 새 모듈을 사용한다면 [허용된 import](checks.md#허용된-import)에 추가해야 합니다.
