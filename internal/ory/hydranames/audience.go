// Package hydranames는 Hydra가 표준과 다른 이름으로 받거나 내보내는 값을 표준 이름과 잇는다. 인가 요청의 resource(RFC 8707)를
// Hydra의 audience로 바꾸고(Audience), 리프레시 토큰을 요청하는 scope의 이름(RefreshScopes)을 정하고 표준 이름으로
// 바꾼다(StandardScopes).
package hydranames

import (
	"net/url"
	"slices"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
)

// Resources는 인가 요청 주소(request_url)의 resource 값이다. Hydra는 resource를 따로 알려 주지 않는다. 주소를 읽을 수 없으면 err다.
func Resources(req *hydraapi.OAuth2ConsentRequest) ([]string, error) {
	address, err := url.Parse(value(req.RequestUrl))
	if err != nil {
		return nil, err
	}
	return address.Query()["resource"], nil
}

// Audience는 req를 수락할 때 액세스 토큰에 줄 audience다. Hydra는 resource를 audience로 바꾸지 않으므로 요청한 audience에 resources를 더한다.
// resource는 클라이언트에 등록된 audience 중 같은 주소(sameResource)가 있어야 하고, 없는 값이 하나라도 있으면 registered가 false다.
// 액세스 토큰에는 클라이언트가 보낸 문자열이 아니라 등록된 값을 준다.
func Audience(req *hydraapi.OAuth2ConsentRequest, resources []string) (granted []string, registered bool) {
	granted = append([]string{}, value(req.RequestedAccessTokenAudience)...)
	clientAudience := value(value(req.Client).Audience)
	for _, resource := range resources {
		i := slices.IndexFunc(clientAudience, func(registered string) bool { return sameResource(registered, resource) })
		if i < 0 {
			return nil, false
		}
		if !slices.Contains(granted, clientAudience[i]) {
			granted = append(granted, clientAudience[i])
		}
	}
	return granted, true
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

// value는 p가 가리키는 값이다. p가 nil이면 빈 값이다.
func value[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
