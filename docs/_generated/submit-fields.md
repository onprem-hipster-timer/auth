<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

<!-- 로그인 /self-service/login -->
<!-- submit-fields:login:start -->

| method | 필드 |
| --- | --- |
| `code` | `address`, `code`, `csrf_token`, `identifier`, `method`, `resend`, `transient_payload`(객체) |
| `identifier_first` | `csrf_token`, `identifier`, `method`, `transient_payload`(객체) |
| `lookup_secret` | `csrf_token`, `lookup_secret`, `method` |
| `oidc` | `csrf_token`, `id_token`, `id_token_nonce`, `method`, `provider`, `traits`(객체), `transient_payload`(객체), `upstream_parameters`(객체) |
| `passkey` | `csrf_token`, `method`, `passkey_login` |
| `password` | `csrf_token`, `identifier`, `method`, `password`, `password_identifier`, `transient_payload`(객체) |
| `saml` | `csrf_token`, `method`, `provider`, `transient_payload`(객체) |
| `totp` | `csrf_token`, `method`, `totp_code`, `transient_payload`(객체) |
| `webauthn` | `csrf_token`, `identifier`, `method`, `transient_payload`(객체), `webauthn_login` |

<!-- submit-fields:login:end -->

<!-- 회원 가입 /self-service/registration -->
<!-- submit-fields:registration:start -->

| method | 필드 |
| --- | --- |
| `code` | `code`, `csrf_token`, `method`, `resend`, `traits`(객체), `transient_payload`(객체) |
| `oidc` | `csrf_token`, `id_token`, `id_token_nonce`, `method`, `provider`, `traits`(객체), `transient_payload`(객체), `upstream_parameters`(객체) |
| `passkey` | `csrf_token`, `method`, `passkey_register`, `traits`(객체), `transient_payload`(객체) |
| `password` | `csrf_token`, `method`, `password`, `traits`(객체), `transient_payload`(객체) |
| `profile` | `csrf_token`, `method`, `screen`, `traits`(객체), `transient_payload`(객체) |
| `saml` | `csrf_token`, `method`, `provider`, `traits`(객체), `transient_payload`(객체) |
| `webauthn` | `csrf_token`, `method`, `traits`(객체), `transient_payload`(객체), `webauthn_register`, `webauthn_register_displayname` |

<!-- submit-fields:registration:end -->

<!-- 설정 변경 /self-service/settings -->
<!-- submit-fields:settings:start -->

| method | 필드 |
| --- | --- |
| `lookup_secret` | `csrf_token`, `lookup_secret_confirm`(불리언), `lookup_secret_disable`(불리언), `lookup_secret_regenerate`(불리언), `lookup_secret_reveal`(불리언), `method`, `transient_payload`(객체) |
| `oidc` | `flow`, `link`, `method`, `traits`(객체), `transient_payload`(객체), `unlink`, `upstream_parameters`(객체) |
| `passkey` | `csrf_token`, `method`, `passkey_remove`, `passkey_settings_register` |
| `password` | `csrf_token`, `method`, `password`, `transient_payload`(객체) |
| `profile` | `csrf_token`, `method`, `traits`(객체), `transient_payload`(객체) |
| `saml` | `csrf_token`, `flow`, `link`, `method`, `traits`(객체), `transient_payload`(객체), `unlink` |
| `totp` | `csrf_token`, `method`, `totp_code`, `totp_unlink`(불리언), `transient_payload`(객체) |
| `webauthn` | `csrf_token`, `method`, `transient_payload`(객체), `webauthn_register`, `webauthn_register_displayname`, `webauthn_remove` |

<!-- submit-fields:settings:end -->

<!-- 이메일 인증 /self-service/verification -->
<!-- submit-fields:verification:start -->

| method | 필드 |
| --- | --- |
| `code` | `code`, `csrf_token`, `email`, `method`, `transient_payload`(객체) |
| `link` | `csrf_token`, `email`, `method`, `transient_payload`(객체) |

<!-- submit-fields:verification:end -->

<!-- 계정 복구 /self-service/recovery -->
<!-- submit-fields:recovery:start -->

| method | 필드 |
| --- | --- |
| `code` | `code`, `csrf_token`, `email`, `method`, `recovery_address`, `recovery_confirm_address`, `recovery_select_address`, `screen`, `transient_payload`(객체) |
| `link` | `csrf_token`, `email`, `method`, `transient_payload`(객체) |

<!-- submit-fields:recovery:end -->
