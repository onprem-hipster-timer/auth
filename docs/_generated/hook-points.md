<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

<!-- hook-points:start -->

| 플로우 | method | 훅 | 결정 |
| --- | --- | --- | --- |
| `login` | `password` | `web_hook`(`/login`, 훅 주소가 있을 때), `require_verified_address` | config가 정함 |
| `login` | `code` | - | config가 정하지 않음 |
| `login` | `lookup_secret` | - | config가 정하지 않음 |
| `login` | `oidc` | - | config가 정하지 않음 |
| `login` | `passkey` | - | config가 정하지 않음 |
| `login` | `totp` | - | config가 정하지 않음 |
| `login` | `webauthn` | - | config가 정하지 않음 |
| `login` | `identifier_first` | - | config가 정하지 않음 |
| `login` | `saml` | - | config가 정하지 않음 |
| `login` | 모든 method(`after.hooks`) | 빈 목록 | config가 정함 |
| `registration` | `password` | `show_verification_ui` | config가 정함 |
| `registration` | `oidc` | `session` | config가 정함 |
| `registration` | `code` | - | config가 정하지 않음 |
| `registration` | `passkey` | - | config가 정하지 않음 |
| `registration` | `webauthn` | - | config가 정하지 않음 |
| `registration` | `profile` | - | config가 정하지 않음 |
| `registration` | `saml` | - | config가 정하지 않음 |
| `registration` | 모든 method(`after.hooks`) | 빈 목록 | config가 정함 |
| `settings` | `profile` | `web_hook`(`/settings/profile`, 훅 주소가 있을 때) | config가 정함 |
| `settings` | `password` | `web_hook`(`/settings/password`, 훅 주소가 있을 때), `revoke_active_sessions` | config가 정함 |
| `settings` | `oidc` | `web_hook`(`/settings/oidc`, 훅 주소가 있을 때) | config가 정함 |
| `settings` | `lookup_secret` | - | config가 정하지 않음 |
| `settings` | `passkey` | - | config가 정하지 않음 |
| `settings` | `totp` | - | config가 정하지 않음 |
| `settings` | `webauthn` | - | config가 정하지 않음 |
| `settings` | `saml` | - | config가 정하지 않음 |
| `settings` | 모든 method(`after.hooks`) | 빈 목록 | config가 정함 |
| `recovery` | 모든 method(`after.hooks`) | `revoke_active_sessions` | config가 정함 |
| `verification` | 모든 method(`after.hooks`) | 빈 목록 | config가 정함 |

<!-- hook-points:end -->
