<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

<!-- fixed-settings:kratos:start -->

| 설정 키 | 값 |
| --- | --- |
| `feature_flags.choose_recovery_address` | `false` |
| `feature_flags.use_continue_with_transitions` | `true` |
| `identity.default_schema_id` | `default` |
| `identity.schemas` | config가 만드는 목록 |
| `oauth2_provider.url` | `http://127.0.0.1:4445` |
| `selfservice.flows.login.after.hooks` | 빈 목록 |
| `selfservice.flows.login.after.password.hooks` | config가 만드는 목록 |
| `selfservice.flows.recovery.after.hooks` | config가 만드는 목록 |
| `selfservice.flows.recovery.use` | `code` |
| `selfservice.flows.registration.after.hooks` | 빈 목록 |
| `selfservice.flows.registration.after.oidc.hooks` | config가 만드는 목록 |
| `selfservice.flows.registration.after.password.hooks` | config가 만드는 목록 |
| `selfservice.flows.settings.after.hooks` | 빈 목록 |
| `selfservice.flows.settings.after.oidc.hooks` | 빈 목록 |
| `selfservice.flows.settings.after.password.hooks` | config가 만드는 목록 |
| `selfservice.flows.settings.after.profile.hooks` | 빈 목록 |
| `selfservice.flows.verification.after.hooks` | 빈 목록 |
| `selfservice.flows.verification.use` | `code` |
| `serve.admin.host` | `127.0.0.1` |
| `serve.admin.port` | `4434` |
| `serve.admin.tls.cert.base64` | 빈 값 |
| `serve.admin.tls.cert.path` | 빈 값 |
| `serve.admin.tls.key.base64` | 빈 값 |
| `serve.admin.tls.key.path` | 빈 값 |
| `serve.public.host` | `127.0.0.1` |
| `serve.public.port` | `4433` |
| `serve.public.tls.cert.base64` | 빈 값 |
| `serve.public.tls.cert.path` | 빈 값 |
| `serve.public.tls.key.base64` | 빈 값 |
| `serve.public.tls.key.path` | 빈 값 |

auth가 정하는 변수(`kratos.env`에 쓸 수 없음): `DSN`, `SERVE_PUBLIC_BASE_URL`, `SELFSERVICE_DEFAULT_BROWSER_RETURN_URL`, `SELFSERVICE_FLOWS_LOGIN_UI_URL`, `SELFSERVICE_FLOWS_REGISTRATION_UI_URL`, `SELFSERVICE_FLOWS_VERIFICATION_UI_URL`, `SELFSERVICE_FLOWS_RECOVERY_UI_URL`, `SELFSERVICE_FLOWS_SETTINGS_UI_URL`, `SELFSERVICE_FLOWS_ERROR_UI_URL`, `SECRETS_DEFAULT`, `SECRETS_COOKIE`, `SECRETS_CIPHER`, `COURIER_SMTP_CONNECTION_URI`

<!-- fixed-settings:kratos:end -->

<!-- fixed-settings:hydra:start -->

| 설정 키 | 값 |
| --- | --- |
| `clients.http.disallow_private_ip_ranges` | `true` |
| `clients.http.private_ip_exception_urls` | config가 만드는 목록 |
| `oauth2.allowed_top_level_claims` | config가 만드는 목록 |
| `oauth2.pkce.enforced` | `true` |
| `oauth2.pkce.enforced_for_public_clients` | `true` |
| `oauth2.refresh_token_hook` | `http://127.0.0.1:9001/hooks/refresh-token` |
| `serve.admin.host` | `127.0.0.1` |
| `serve.admin.port` | `4445` |
| `serve.admin.tls.enabled` | `false` |
| `serve.public.host` | `127.0.0.1` |
| `serve.public.port` | `4444` |
| `serve.public.tls.enabled` | `false` |
| `serve.tls.enabled` | `false` |
| `strategies.access_token` | `jwt` |
| `strategies.jwt.scope_claim` | `both` |
| `urls.identity_provider.url` | `http://127.0.0.1:4434` |
| `webfinger.oidc_discovery.supported_scope` | config가 만드는 목록 |

auth가 정하는 변수(`hydra.env`에 쓸 수 없음): `DSN`, `URLS_SELF_ISSUER`, `SECRETS_SYSTEM`, `URLS_LOGIN`, `URLS_CONSENT`, `URLS_LOGOUT`, `URLS_POST_LOGOUT_REDIRECT`, `TTL_ACCESS_TOKEN`, `TTL_ID_TOKEN`, `TTL_REFRESH_TOKEN`

<!-- fixed-settings:hydra:end -->

<!-- fixed-settings:kratos-second-factor:start -->

| 설정 키 | 값 |
| --- | --- |
| `selfservice.flows.settings.required_aal` | `highest_available` |
| `selfservice.methods.lookup_secret.enabled` | `true` |
| `selfservice.methods.totp.enabled` | `true` |
| `session.whoami.required_aal` | `highest_available` |

<!-- fixed-settings:kratos-second-factor:end -->
