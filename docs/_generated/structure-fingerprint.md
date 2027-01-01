<!-- go run ./cmd/docgen docs/_generated 가 만든다. 손으로 고치지 않는다 -->

docs/contribute/structure.md의 structure-reviewed에 쓰는 값: 4b2320df8ce6

```text
import cmd/docgen → internal/adapter
import cmd/docgen → internal/apierror
import cmd/docgen → internal/clientid
import cmd/docgen → internal/config
import cmd/docgen → internal/consent
import cmd/docgen → internal/extproc
import cmd/docgen → internal/ory
import cmd/docgen → internal/policy
import cmd/envoyconfig → internal/config
import cmd/policy → internal/clientid
import cmd/policy → internal/config
import cmd/policy → internal/consent
import cmd/policy → internal/extproc
import cmd/policy → internal/ory
import internal/clientid → internal/adapter
import internal/clientid → internal/config
import internal/clientid → internal/ory
import internal/config → internal/apierror
import internal/consent → internal/adapter
import internal/consent → internal/apierror
import internal/consent → internal/clientid
import internal/consent → internal/config
import internal/consent → internal/ory
import internal/extproc → internal/adapter
import internal/extproc → internal/apierror
import internal/extproc → internal/clientid
import internal/extproc → internal/config
import internal/extproc → internal/policy
import internal/ory → internal/adapter
import internal/policy → internal/apierror
import internal/policy → internal/config
import internal/policy → internal/ory
package cmd/apispec
package cmd/docgen
package cmd/docgen/internal/checks
package cmd/docgen/internal/docformat
package cmd/docgen/internal/routing
package cmd/docgen/internal/settings
package cmd/docgen/internal/structure
package cmd/envoyconfig
package cmd/policy
package cmd/policy/internal/database
package internal/adapter/mailhook
package internal/adapter/outbound
package internal/adapter/turnstile
package internal/apierror
package internal/clientid
package internal/clientid/clientconfig
package internal/clientid/clientidtest
package internal/clientid/internal/cache
package internal/clientid/internal/doh
package internal/clientid/internal/hydraclient
package internal/clientid/internal/urlshape
package internal/clientid/oauthflow
package internal/clientid/oauthflow/internal/tokenrequest
package internal/clientid/smokescreen
package internal/clientid/tempchatgptappauth
package internal/clientid/tempclaudecoderedirect
package internal/config/envoyconfig
package internal/config/envoyconfig/internal/accesslog
package internal/config/envoyconfig/internal/adminlistener
package internal/config/envoyconfig/internal/cluster
package internal/config/envoyconfig/internal/httpfilter
package internal/config/envoyconfig/internal/outboundlistener
package internal/config/envoyconfig/internal/route
package internal/config/envoyconfig/internal/typedconfig
package internal/config/envvar
package internal/config/hydraconfig
package internal/config/kratosconfig
package internal/config/layout
package internal/config/operatorenv
package internal/consent
package internal/consent/internal/accessrecord
package internal/consent/internal/approvals
package internal/consent/internal/hydra
package internal/consent/internal/identityclaims
package internal/consent/internal/kratosadmin
package internal/consent/internal/refreshhook
package internal/consent/internal/reply
package internal/consent/internal/urlclient
package internal/extproc
package internal/extproc/extproctest
package internal/extproc/hooktoken
package internal/ory/hydraapi
package internal/ory/hydranames
package internal/ory/kratosapi
package internal/ory/whoami
package internal/policy
package internal/policy/internal/inspect
package internal/policy/internal/submission
package tools/screenstest
package tools/structcheck
```
