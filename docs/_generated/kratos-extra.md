<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

??? note "Kratos 추가 설정(JSON)"

    ```json
    {
      "selfservice": {
        "flows": {
          "login": {
            "after": {
              "password": {
                "hooks": [
                  {
                    "config": {
                      "auth": {
                        "config": {
                          "in": "header",
                          "name": "Authorization",
                          "value": "(KRATOS_HOOK_AUTHORIZATION)"
                        },
                        "type": "api_key"
                      },
                      "body": "base64://<Jsonnet 1>",
                      "method": "POST",
                      "response": {
                        "parse": true
                      },
                      "url": "https://app.example.com/kratos-hooks/login"
                    },
                    "hook": "web_hook"
                  },
                  {
                    "hook": "require_verified_address"
                  }
                ]
              }
            }
          },
          "settings": {
            "after": {
              "oidc": {
                "hooks": [
                  {
                    "config": {
                      "auth": {
                        "config": {
                          "in": "header",
                          "name": "Authorization",
                          "value": "(KRATOS_HOOK_AUTHORIZATION)"
                        },
                        "type": "api_key"
                      },
                      "body": "base64://<Jsonnet 2>",
                      "method": "POST",
                      "response": {
                        "parse": true
                      },
                      "url": "https://app.example.com/kratos-hooks/settings/oidc"
                    },
                    "hook": "web_hook"
                  }
                ]
              },
              "password": {
                "hooks": [
                  {
                    "config": {
                      "auth": {
                        "config": {
                          "in": "header",
                          "name": "Authorization",
                          "value": "(KRATOS_HOOK_AUTHORIZATION)"
                        },
                        "type": "api_key"
                      },
                      "body": "base64://<Jsonnet 2>",
                      "method": "POST",
                      "response": {
                        "parse": true
                      },
                      "url": "https://app.example.com/kratos-hooks/settings/password"
                    },
                    "hook": "web_hook"
                  },
                  {
                    "hook": "revoke_active_sessions"
                  }
                ]
              },
              "profile": {
                "hooks": [
                  {
                    "config": {
                      "auth": {
                        "config": {
                          "in": "header",
                          "name": "Authorization",
                          "value": "(KRATOS_HOOK_AUTHORIZATION)"
                        },
                        "type": "api_key"
                      },
                      "body": "base64://<Jsonnet 2>",
                      "method": "POST",
                      "response": {
                        "parse": true
                      },
                      "url": "https://app.example.com/kratos-hooks/settings/profile"
                    },
                    "hook": "web_hook"
                  }
                ]
              }
            }
          }
        }
      },
      "session": {
        "whoami": {
          "tokenizer": {
            "templates": {
              "api": {
                "claims_mapper_url": "base64://<Jsonnet 3>",
                "jwks_url": "http://127.0.0.1:4445/admin/keys/app.api-token",
                "ttl": "900s"
              }
            }
          }
        }
      }
    }
    ```

??? note "Jsonnet 1(selfservice.flows.login.after.password.hooks[0].config.body)"

    ```jsonnet
    function(ctx) if ctx.identity.schema_id != "guest" then error 'cancel' else {
      identity_id: ctx.identity.id,
      schema_id: ctx.identity.schema_id,
    }
    ```

??? note "Jsonnet 2(selfservice.flows.settings.after.oidc.hooks[0].config.body)"

    이 Jsonnet을 함께 쓰는 위치 `selfservice.flows.settings.after.password.hooks[0].config.body`, `selfservice.flows.settings.after.profile.hooks[0].config.body`

    ```jsonnet
    function(ctx) if ctx.identity.schema_id != "guest" then error 'cancel' else {
      identity_id: ctx.identity.id,
      schema_id: ctx.identity.schema_id,
      traits: ctx.identity.traits,
    }
    ```

??? note "Jsonnet 3(session.whoami.tokenizer.templates.api.claims_mapper_url)"

    ```jsonnet
    local settings = {"aud":"app","iss":"https://auth.example.com/"};
    local identity = std.extVar('session').identity;
    local traits = identity.traits;
    local email = if 'email' in traits then traits.email else null;
    local addresses = if 'verifiable_addresses' in identity then identity.verifiable_addresses else [];
    local verified = [
      a
      for a in addresses
      if a.via == 'email' && a.verified && email != null && std.asciiLower(a.value) == std.asciiLower(email)
    ];

    {
      claims: {
        iss: settings.iss,
        aud: settings.aud,
        schema_id: identity.schema_id,
        [if email != null then 'email' else null]: email,
        email_verified: std.length(verified) > 0,
        [if 'name' in traits then 'name' else null]: traits.name,
      },
    }
    ```
