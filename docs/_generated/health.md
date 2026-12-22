<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 검사 대상 | 검사 요청 | 간격 | 응답 제한 시간 | 비정상 판정 | 정상 판정 |
| --- | --- | --- | --- | --- | --- |
| policy 서비스 | gRPC 상태 확인(`grpc.health.v1.Health/Check`, 전체 서비스) | 2초 | 1초 | 연결 실패 또는 제한 시간 초과 연속 2회 | 연속 2회 성공 |
| hook-client(`KRATOS_HOOK_URL` 설정 시) | gRPC 상태 확인(`grpc.health.v1.Health/Check`, 전체 서비스). Hydra를 호출하지 않음 | 2초 | 1초 | 연결 실패 또는 제한 시간 초과 연속 2회 | 연속 2회 성공 |
| Smokescreen(`CLIENT_ID_METADATA_ENABLED` 설정 시) | TCP 연결. 아무것도 보내지 않음 | 2초 | 1초 | 연결 실패 또는 제한 시간 초과 연속 2회 | 연속 2회 성공 |
| 인가 서비스 | `GET /health/alive` | 2초 | 1초 | 연결 실패 또는 제한 시간 초과 연속 2회, 또는 200이 아닌 응답 1회 | 연속 2회 성공 |
| Kratos | `GET /health/alive` | 2초 | 1초 | 연결 실패 또는 제한 시간 초과 연속 2회, 또는 200이 아닌 응답 1회 | 연속 2회 성공 |
| Hydra | `GET /health/alive` | 2초 | 1초 | 연결 실패 또는 제한 시간 초과 연속 2회, 또는 200이 아닌 응답 1회 | 연속 2회 성공 |
