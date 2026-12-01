<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 요청 헤더 | Envoy의 처리 | 대상 요청 |
| --- | --- | --- |
| `authorization` | 제거 | Kratos로 가는 설정 변경의 GET 이외 요청 |
| `x-forwarded-for` | 제거 | 공개 리스너의 모든 요청 |
| `true-client-ip` | 받은 값을 지우고 Envoy가 정한 클라이언트 주소(포트 없이)를 넣음 | 공개 리스너의 모든 요청 |
| `x-real-ip` | 제거 | 공개 리스너의 모든 요청 |
| `cf-connecting-ip` | 제거 | 공개 리스너의 모든 요청 |
| `cf-ipcity` | 제거 | 공개 리스너의 모든 요청 |
| `cf-ipcountry` | 제거 | 공개 리스너의 모든 요청 |
