<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 구간 | 상한 | 초과 시 |
| --- | --- | --- |
| 요청을 받기 시작해 Kratos·Hydra로 다 넘길 때까지(policy 서비스를 기다리는 시간 포함) | 60초 | Envoy가 408로 답한다 |
| policy 서비스가 메시지 하나에 답하기까지 | 27초 | 요청을 넘기지 않고 Envoy가 504로 답한다 |
| Kratos에 연결하기까지 | 3초 | Envoy가 503으로 답한다 |
| Kratos가 응답하기까지 | 15초 | Envoy가 504로 답한다 |
| Kratos로 가는 요청 본문 | 1,048,576바이트 | Kratos에 넘기지 않고 Envoy가 413으로 답한다 |
