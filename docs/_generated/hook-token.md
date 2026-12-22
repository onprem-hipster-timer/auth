<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 항목 | 값 |
| --- | --- |
| 토큰 요청 | `POST http://127.0.0.1:4444/oauth2/token`(`grant_type=client_credentials`, `client_id`, `client_secret`, `audience` 폼) |
| 토큰을 요청하는 시점 | 훅 요청이 왔는데 받아 둔 토큰이 없거나 갱신 시점이 지났을 때. 동시에 온 훅 요청은 토큰 요청 하나를 기다림 |
| 갱신 시점 | 토큰을 요청한 때부터 `expires_in`에서 30초를 뺀 시간이 지났을 때. 30초가 유효 시간의 절반보다 길면 절반이 지났을 때 |
| 훅 클라이언트 등록 | `DELETE http://127.0.0.1:4445/admin/clients/<client_id>` 뒤 `POST http://127.0.0.1:4445/admin/clients`. 첫 토큰 요청 전에 한 번, 토큰 요청에 Hydra가 `invalid_client`로 응답했을 때 한 번 더 등록하고 토큰을 다시 요청함 |
| 훅 요청 하나의 토큰을 기다리는 시간 | 5초(앞선 요청이 받는 토큰을 기다리는 시간과 등록 포함) |
| 토큰을 받지 못했을 때 | 훅 요청을 애플리케이션에 전달하지 않고 401로 응답. 다음 훅 요청이 토큰을 다시 요청함 |
| hook-client에 연결하지 못했을 때 | 훅 요청을 애플리케이션에 전달하지 않고 500으로 응답 |
