package consent

import (
	"net/url"
	"slices"

	"github.com/onprem-hipster-timer/auth/internal/consent/internal/urlclient"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
)

// invalidTarget은 클라이언트에 등록되지 않은 resource가 있거나 resource가 있어야 하는데 없는 인가 요청을 거부할 때 Hydra에 보내는 OAuth 2.0 오류다(RFC 8707 2절).
var invalidTarget = map[string]any{
	"error":             "invalid_target",
	"error_description": "The requested resource is invalid, missing, unknown, or malformed.",
}

// audience는 req를 수락할 때 액세스 토큰에 줄 audience다. 요청한 audience에 인가 요청 주소(request_url)의 resource 값을 더한다.
// resource는 클라이언트에 등록된 audience 중 문자열이 똑같은 값이 있어야 하고, 없는 값이 하나라도 있으면 registered가 false다.
// client_id가 https 주소인 클라이언트(urlclient.Is)의 인가 요청에 resource가 없어도 registered가 false다. 이 클라이언트는
// 언제나 resource를 보낸다(MCP 인가 명세). Hydra는 resource를 audience로 바꾸지 않는다.
func audience(req *hydraapi.OAuth2ConsentRequest) (granted []string, registered bool, err error) {
	granted = slices.Clone(nonNil(value(req.RequestedAccessTokenAudience)))
	address, err := url.Parse(value(req.RequestUrl))
	if err != nil {
		return nil, false, err
	}
	clientAudience := value(value(req.Client).Audience)
	resources := address.Query()["resource"]
	if len(resources) == 0 && urlclient.Is(req) {
		return nil, false, nil
	}
	for _, resource := range resources {
		if !slices.Contains(clientAudience, resource) {
			return nil, false, nil
		}
		if !slices.Contains(granted, resource) {
			granted = append(granted, resource)
		}
	}
	return granted, true, nil
}
