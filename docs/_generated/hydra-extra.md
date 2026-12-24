<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

??? note "Hydra 추가 설정(JSON)"

    ```json
    {
      "clients": {
        "http": {
          "disallow_private_ip_ranges": true,
          "private_ip_exception_urls": [
            "http://127.0.0.1:9001/hooks/refresh-token",
            "http://127.0.0.1:4434/admin/sessions/*"
          ]
        }
      },
      "oauth2": {
        "allowed_top_level_claims": [
          "schema_id",
          "email",
          "email_verified",
          "name"
        ],
        "pkce": {
          "enforced": true,
          "enforced_for_public_clients": true
        },
        "refresh_token_hook": "http://127.0.0.1:9001/hooks/refresh-token"
      },
      "serve": {
        "admin": {
          "host": "127.0.0.1",
          "port": 4445,
          "tls": {
            "enabled": false
          }
        },
        "public": {
          "host": "127.0.0.1",
          "port": 4444,
          "tls": {
            "enabled": false
          }
        },
        "tls": {
          "enabled": false
        }
      },
      "strategies": {
        "access_token": "jwt",
        "jwt": {
          "scope_claim": "both"
        }
      },
      "urls": {
        "identity_provider": {
          "url": "http://127.0.0.1:4434"
        }
      },
      "webfinger": {
        "oidc_discovery": {
          "supported_scope": [
            "mcp:read",
            "mcp:write"
          ]
        }
      }
    }
    ```
