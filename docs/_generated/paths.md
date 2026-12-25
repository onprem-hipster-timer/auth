<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

| 요청 경로 | 전달 대상 | 전달되는 경로 |
| --- | --- | --- |
| `/identity/self-service/login/api` | Kratos | `/self-service/login/api` |
| `/identity/self-service/login?flow=f` | Kratos | `/self-service/login?flow=f` |
| `/identity/sessions/whoami` | Kratos | `/sessions/whoami` |
| `/identity/` | Kratos | `/` |
| `/identity` | 없음(Envoy가 404로 응답) | 없음 |
| `/Identity/x` | 없음(Envoy가 404로 응답) | 없음 |
| `/consent?consent_challenge=c` | 인가 서비스 | `/consent?consent_challenge=c` |
| `/consent/request?consent_challenge=c` | 인가 서비스 | `/consent/request?consent_challenge=c` |
| `/consents` | 없음(Envoy가 404로 응답) | 없음 |
| `/hooks/refresh-token` | 없음(Envoy가 404로 응답) | 없음 |
| `/oauth2/auth` | Hydra | `/oauth2/auth` |
| `/oauth2/token` | Hydra | `/oauth2/token` |
| `/.well-known/openid-configuration` | Hydra | `/.well-known/openid-configuration` |
| `/.well-known/oauth-authorization-server` | Hydra | `/.well-known/oauth-authorization-server` |
| `/.well-known/jwks.json` | Hydra | `/.well-known/jwks.json` |
| `/oauth2/revoke` | Hydra | `/oauth2/revoke` |
| `/oauth2/sessions/logout` | Hydra | `/oauth2/sessions/logout` |
| `/userinfo` | Hydra | `/userinfo` |
| `/oauth2/fallbacks/error` | Hydra | `/oauth2/fallbacks/error` |
| `/oauth2/device/auth` | 없음(Envoy가 404로 응답) | 없음 |
| `/health/ready` | `/health/alive`가 200인 상태이면 Kratos, Kratos가 200으로 답하면 이어서 Hydra | `/health/ready` |
| `/health/ready?x=1` | `/health/alive`가 200인 상태이면 Kratos, Kratos가 200으로 답하면 이어서 Hydra | `/health/ready?x=1` |
| `/health/alive` | 없음(Envoy가 직접 응답) | 없음 |
| `/health/alive?x=1` | 없음(Envoy가 직접 응답) | 없음 |
| `/` | 없음(Envoy가 404로 응답) | 없음 |
