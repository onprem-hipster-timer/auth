<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 클라이언트가 보낸 경로 | 가는 곳 | 받는 경로 |
| --- | --- | --- |
| `/identity/self-service/login/api` | Kratos | `/self-service/login/api` |
| `/identity/self-service/login?flow=f` | Kratos | `/self-service/login?flow=f` |
| `/identity/sessions/whoami` | Kratos | `/sessions/whoami` |
| `/identity/` | Kratos | `/` |
| `/identity` | Hydra | `/identity` |
| `/Identity/x` | Hydra | `/Identity/x` |
| `/oauth2/token` | Hydra | `/oauth2/token` |
| `/.well-known/openid-configuration` | Hydra | `/.well-known/openid-configuration` |
| `/health/ready` | Hydra | `/health/ready` |
