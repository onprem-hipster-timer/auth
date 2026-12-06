package urlclient

import (
	"net/url"
	"slices"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
)

// Audience는 모든 클라이언트의 req를 수락할 때 액세스 토큰에 줄 audience다. 요청한 audience에 인가 요청 주소(request_url)의 resource 값을 더한다.
// resource는 클라이언트에 등록된 audience 중 같은 주소(sameResource)가 있어야 하고, 없는 값이 하나라도 있으면 registered가 false다.
// 액세스 토큰에는 클라이언트가 보낸 문자열이 아니라 등록된 값을 준다.
// client_id가 https 주소인 클라이언트(Is)의 인가 요청에 resource가 없어도 registered가 false다. 이 클라이언트는
// 언제나 resource를 보낸다(MCP 인가 명세). Hydra는 resource를 audience로 바꾸지 않는다.
func Audience(req *hydraapi.OAuth2ConsentRequest) (granted []string, registered bool, err error) {
	granted = append([]string{}, value(req.RequestedAccessTokenAudience)...)
	address, err := url.Parse(value(req.RequestUrl))
	if err != nil {
		return nil, false, err
	}
	clientAudience := value(value(req.Client).Audience)
	resources := address.Query()["resource"]
	if len(resources) == 0 && Is(req) {
		return nil, false, nil
	}
	for _, resource := range resources {
		i := slices.IndexFunc(clientAudience, func(registered string) bool { return sameResource(registered, resource) })
		if i < 0 {
			return nil, false, nil
		}
		if !slices.Contains(granted, clientAudience[i]) {
			granted = append(granted, clientAudience[i])
		}
	}
	return granted, true, nil
}

// sameResource는 a와 b가 같은 주소이면 true다. 문자열이 똑같거나, 경로가 비어 있는 주소와 경로가 /인 주소의 차이뿐일 때다
// (RFC 3986 6.2.3). 경로 없는 주소를 URL로 만드는 클라이언트는 끝에 /를 붙여 보낸다.
func sameResource(a, b string) bool {
	return a == b || withoutRootSlash(a) == withoutRootSlash(b)
}

// withoutRootSlash는 경로가 /뿐이고 쿼리와 프래그먼트가 없는 주소에서 끝의 /를 뺀다. 그 밖의 주소는 그대로다.
func withoutRootSlash(resource string) string {
	u, err := url.Parse(resource)
	if err != nil || u.Path != "/" || u.RawPath != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return resource
	}
	return strings.TrimSuffix(resource, "/")
}
