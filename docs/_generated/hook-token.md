<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 항목 | 값 |
| --- | --- |
| 토큰 요청 | `POST http://127.0.0.1:4444/oauth2/token`(`grant_type=client_credentials`, `client_id`, `client_secret`, `audience` 폼) |
| 토큰 응답 제한 시간 | 5초 |
| 새 토큰을 받는 시점 | 받은 토큰의 유효 시간이 절반 지났을 때 |
| 토큰을 받지 못했을 때 | 1초마다 다시 요청하고, 그동안 받아 둔 토큰을 만료될 때까지 넣음 |
| 넣을 토큰이 없을 때 | 훅 요청을 애플리케이션에 전달하지 않고 401로 응답 |
