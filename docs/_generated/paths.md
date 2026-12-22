<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 요청 경로 | 전달 대상 | 전달되는 경로 |
| --- | --- | --- |
| `/identity/self-service/login/api` | Kratos | `/self-service/login/api` |
| `/identity/self-service/login?flow=f` | Kratos | `/self-service/login?flow=f` |
| `/identity/sessions/whoami` | Kratos | `/sessions/whoami` |
| `/identity/` | Kratos | `/` |
| `/identity` | Hydra | `/identity` |
| `/Identity/x` | Hydra | `/Identity/x` |
| `/consent?consent_challenge=c` | 인가 서비스 | `/consent?consent_challenge=c` |
| `/consent/request?consent_challenge=c` | 인가 서비스 | `/consent/request?consent_challenge=c` |
| `/consents` | Hydra | `/consents` |
| `/hooks/refresh-token` | Hydra | `/hooks/refresh-token` |
| `/oauth2/token` | Hydra | `/oauth2/token` |
| `/.well-known/openid-configuration` | Hydra | `/.well-known/openid-configuration` |
| `/health/ready` | `/health/alive`가 200인 상태이면 Kratos, Kratos가 200으로 답하면 이어서 Hydra | `/health/ready` |
| `/health/ready?x=1` | `/health/alive`가 200인 상태이면 Kratos, Kratos가 200으로 답하면 이어서 Hydra | `/health/ready?x=1` |
| `/health/alive` | 없음(Envoy가 직접 응답) | 없음 |
| `/health/alive?x=1` | 없음(Envoy가 직접 응답) | 없음 |
| `/` | 없음(Envoy가 404로 응답) | 없음 |
