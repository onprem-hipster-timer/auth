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
