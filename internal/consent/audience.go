package consent

import (
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/urlclient"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydranames"
)

// invalidTarget은 클라이언트에 등록되지 않은 resource가 있거나 resource가 있어야 하는데 없는 인가 요청을 거부할 때 Hydra에
// 보내는 OAuth 2.0 오류다(RFC 8707 2절).
var invalidTarget = map[string]any{
	"error":             "invalid_target",
	"error_description": "The requested resource is invalid, missing, unknown, or malformed.",
}

// audience는 req를 수락할 때 액세스 토큰에 줄 audience다(hydranames.Audience). 클라이언트에 등록되지 않은 resource가 있으면
// registered가 false다. client_id가 https 주소인 클라이언트(urlclient.Is)의 인가 요청에 resource가 없어도 registered가 false다.
// 이 클라이언트는 언제나 resource를 보낸다(MCP 인가 명세).
func audience(req *hydraapi.OAuth2ConsentRequest) (granted []string, registered bool, err error) {
	resources, err := hydranames.Resources(req)
	if err != nil {
		return nil, false, err
	}
	if len(resources) == 0 && urlclient.Is(req) {
		return nil, false, nil
	}
	granted, registered = hydranames.Audience(req, resources)
	return granted, registered, nil
}
