<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

??? note "Kratos 추가 설정(JSON)"

    ```json
    {
      "feature_flags": {
        "choose_recovery_address": false,
        "use_continue_with_transitions": true
      },
      "identity": {
        "default_schema_id": "default",
        "schemas": [
          {
            "id": "default",
            "url": "file:///etc/config/kratos/identity.schema.json"
          },
          {
            "id": "guest",
            "url": "file:///etc/config/kratos/guest.schema.json"
          }
        ]
      },
      "oauth2_provider": {
        "url": "http://127.0.0.1:4445"
      },
      "selfservice": {
        "flows": {
          "login": {
            "after": {
              "hooks": [],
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
          "recovery": {
            "after": {
              "hooks": [
                {
                  "hook": "revoke_active_sessions"
                }
              ]
            },
            "use": "code"
          },
          "registration": {
            "after": {
              "hooks": [],
              "oidc": {
                "hooks": [
                  {
                    "hook": "session"
                  }
                ]
              },
              "password": {
                "hooks": [
                  {
                    "hook": "show_verification_ui"
                  }
                ]
              }
            }
          },
          "settings": {
            "after": {
              "hooks": [],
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
          },
          "verification": {
            "after": {
              "hooks": []
            },
            "use": "code"
          }
        }
      },
      "serve": {
        "admin": {
          "host": "127.0.0.1",
          "port": 4434,
          "tls": {
            "cert": {
              "base64": "",
              "path": ""
            },
            "key": {
              "base64": "",
              "path": ""
            }
          }
        },
        "public": {
          "host": "127.0.0.1",
          "port": 4433,
          "tls": {
            "cert": {
              "base64": "",
              "path": ""
            },
            "key": {
              "base64": "",
              "path": ""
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
