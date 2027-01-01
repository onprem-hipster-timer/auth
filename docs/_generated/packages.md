<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

<!-- packages:cmd:start -->

| 패키지 |
| --- |
| `cmd/apispec` |
| `cmd/docgen` |
| `cmd/docgen/internal/checks` |
| `cmd/docgen/internal/docformat` |
| `cmd/docgen/internal/routing` |
| `cmd/docgen/internal/settings` |
| `cmd/docgen/internal/structure` |
| `cmd/envoyconfig` |
| `cmd/policy` |
| `cmd/policy/internal/database` |

<!-- packages:cmd:end -->

<!-- packages:internal/adapter:start -->

| 패키지 |
| --- |
| `internal/adapter/mailhook` |
| `internal/adapter/outbound` |
| `internal/adapter/turnstile` |

<!-- packages:internal/adapter:end -->

<!-- packages:internal/apierror:start -->

| 패키지 |
| --- |
| `internal/apierror` |

<!-- packages:internal/apierror:end -->

<!-- packages:internal/clientid:start -->

| 패키지 |
| --- |
| `internal/clientid` |
| `internal/clientid/clientconfig` |
| `internal/clientid/clientidtest` |
| `internal/clientid/internal/cache` |
| `internal/clientid/internal/doh` |
| `internal/clientid/internal/hydraclient` |
| `internal/clientid/internal/urlshape` |
| `internal/clientid/oauthflow` |
| `internal/clientid/oauthflow/internal/tokenrequest` |
| `internal/clientid/smokescreen` |
| `internal/clientid/tempchatgptappauth` |
| `internal/clientid/tempclaudecoderedirect` |

<!-- packages:internal/clientid:end -->

<!-- packages:internal/config:start -->

| 패키지 |
| --- |
| `internal/config/envoyconfig` |
| `internal/config/envoyconfig/internal/accesslog` |
| `internal/config/envoyconfig/internal/adminlistener` |
| `internal/config/envoyconfig/internal/cluster` |
| `internal/config/envoyconfig/internal/httpfilter` |
| `internal/config/envoyconfig/internal/outboundlistener` |
| `internal/config/envoyconfig/internal/route` |
| `internal/config/envoyconfig/internal/typedconfig` |
| `internal/config/envvar` |
| `internal/config/hydraconfig` |
| `internal/config/kratosconfig` |
| `internal/config/layout` |
| `internal/config/operatorenv` |

<!-- packages:internal/config:end -->

<!-- packages:internal/consent:start -->

| 패키지 |
| --- |
| `internal/consent` |
| `internal/consent/internal/accessrecord` |
| `internal/consent/internal/approvals` |
| `internal/consent/internal/hydra` |
| `internal/consent/internal/identityclaims` |
| `internal/consent/internal/kratosadmin` |
| `internal/consent/internal/refreshhook` |
| `internal/consent/internal/reply` |
| `internal/consent/internal/urlclient` |

<!-- packages:internal/consent:end -->

<!-- packages:internal/extproc:start -->

| 패키지 |
| --- |
| `internal/extproc` |
| `internal/extproc/extproctest` |
| `internal/extproc/hooktoken` |

<!-- packages:internal/extproc:end -->

<!-- packages:internal/ory:start -->

| 패키지 |
| --- |
| `internal/ory/hydraapi` |
| `internal/ory/hydranames` |
| `internal/ory/kratosapi` |
| `internal/ory/whoami` |

<!-- packages:internal/ory:end -->

<!-- packages:internal/policy:start -->

| 패키지 |
| --- |
| `internal/policy` |
| `internal/policy/internal/inspect` |
| `internal/policy/internal/submission` |

<!-- packages:internal/policy:end -->

<!-- packages:tools:start -->

| 패키지 |
| --- |
| `tools/screenstest` |
| `tools/structcheck` |

<!-- packages:tools:end -->

<!-- packages:usage:start -->

| 사용하는 쪽 | `internal/apierror` | `internal/ory/` | `internal/adapter/` | `internal/config/` |
| --- | :---: | :---: | :---: | :---: |
| `cmd/policy` |  | ● |  | ● |
| `internal/extproc` | ● |  | ● | ● |
| `internal/policy` | ● | ● |  | ● |
| `internal/consent` | ● | ● | ● | ● |
| `internal/clientid` |  | ● | ● | ● |

<!-- packages:usage:end -->

<!-- packages:shared-imports:start -->

- `internal/config/envoyconfig/internal/httpfilter` → `internal/apierror`
- `internal/ory/whoami` → `internal/adapter/outbound`

<!-- packages:shared-imports:end -->
