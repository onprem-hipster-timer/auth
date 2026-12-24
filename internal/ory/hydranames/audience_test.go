package hydranames_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydranames"
)

func TestResources(t *testing.T) {
	const base = "https://auth.example.com/oauth2/auth?client_id=client-1"
	for _, c := range []struct {
		name, address string
		want          []string
	}{
		{"resource가 없는 주소는 값이 없다", base, nil},
		{"resource를 두 번 보낸 주소는 보낸 순서대로 두 값", base + "&resource=b&resource=a", []string{"b", "a"}},
		{"빈 resource를 보낸 주소는 빈 값 하나", base + "&resource=", []string{""}},
		{"퍼센트 인코딩한 resource는 인코딩을 푼 값", base + "&resource=https%3A%2F%2Fmcp.example.com%2Fmcp", []string{"https://mcp.example.com/mcp"}},
		{"이름의 대소문자가 다른 Resource는 resource로 보지 않는다", base + "&Resource=a", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := hydranames.Resources(&hydraapi.OAuth2ConsentRequest{RequestUrl: &c.address})
			require.NoError(t, err)
			require.Equal(t, c.want, got)
		})
	}
	t.Run("인가 요청 주소가 없으면 값이 없다", func(t *testing.T) {
		got, err := hydranames.Resources(&hydraapi.OAuth2ConsentRequest{})
		require.NoError(t, err)
		require.Empty(t, got)
	})
	t.Run("인가 요청 주소를 읽을 수 없으면 오류", func(t *testing.T) {
		address := "https://auth.example.com/%zz?resource=a"
		_, err := hydranames.Resources(&hydraapi.OAuth2ConsentRequest{RequestUrl: &address})
		require.Error(t, err)
	})
}

// consentRequest는 요청한 audience가 requested이고 클라이언트에 등록된 audience가 registered인 인가 요청이다.
func consentRequest(requested, registered []string) *hydraapi.OAuth2ConsentRequest {
	return &hydraapi.OAuth2ConsentRequest{
		RequestedAccessTokenAudience: &requested,
		Client:                       &hydraapi.OAuth2Client{Audience: &registered},
	}
}

func TestAudience(t *testing.T) {
	const mcp, root = "https://mcp.example.com/mcp", "https://mcp.example.com"
	for _, c := range []struct {
		name                             string
		requested, registered, resources []string
		want                             []string
	}{
		{"resource가 없으면 요청한 audience만", []string{"app-api"}, []string{"app-api", mcp}, nil, []string{"app-api"}},
		{"resource만 있으면 resource를 audience로", nil, []string{"app-api", mcp}, []string{mcp}, []string{mcp}},
		{"요청한 audience와 resource가 다르면 두 값을 audience로", []string{"app-api"}, []string{"app-api", mcp}, []string{mcp}, []string{"app-api", mcp}},
		{"요청한 audience와 resource가 같으면 그 값 하나", []string{mcp}, []string{mcp}, []string{mcp}, []string{mcp}},
		{"같은 resource가 두 번 있으면 그 값 하나", nil, []string{mcp}, []string{mcp, mcp}, []string{mcp}},
		{"경로 없이 등록된 주소에 /를 붙인 resource는 등록된 값", nil, []string{root}, []string{root + "/"}, []string{root}},
		{"경로 /로 등록된 주소에서 /를 뺀 resource는 등록된 값", nil, []string{root + "/"}, []string{root}, []string{root + "/"}},
		{"끝의 /만 다른 경로 없는 resource 둘은 등록된 값 하나", nil, []string{root}, []string{root, root + "/"}, []string{root}},
	} {
		t.Run(c.name, func(t *testing.T) {
			granted, registered := hydranames.Audience(consentRequest(c.requested, c.registered), c.resources)
			require.True(t, registered)
			require.Equal(t, c.want, granted)
		})
	}
	for _, c := range []struct {
		name                  string
		registered, resources []string
	}{
		{"등록된 audience가 없는 클라이언트의 resource", nil, []string{mcp}},
		{"등록된 resource와 함께 보낸 등록되지 않은 resource", []string{mcp}, []string{mcp, "https://other.example.com/mcp"}},
		{"빈 resource", []string{mcp}, []string{""}},
		{"경로가 있는 주소의 끝에 /를 붙인 resource", []string{mcp}, []string{mcp + "/"}},
		{"경로 없는 주소에 /와 쿼리를 붙인 resource", []string{root}, []string{root + "/?a=/"}},
		{"경로 없는 주소에 /와 빈 쿼리를 붙인 resource", []string{root}, []string{root + "/?"}},
		{"경로 없는 주소에 /와 프래그먼트를 붙인 resource", []string{root}, []string{root + "/#/"}},
		{"경로 없는 주소에 /를 두 번 붙인 resource", []string{root}, []string{root + "//"}},
	} {
		t.Run(c.name+"는 등록되지 않은 값이라 줄 audience가 없다", func(t *testing.T) {
			granted, registered := hydranames.Audience(consentRequest([]string{"app-api"}, c.registered), c.resources)
			require.False(t, registered)
			require.Nil(t, granted)
		})
	}
	t.Run("요청한 audience와 클라이언트가 없는 인가 요청은 nil이 아닌 빈 audience", func(t *testing.T) {
		granted, registered := hydranames.Audience(&hydraapi.OAuth2ConsentRequest{}, nil)
		require.True(t, registered)
		require.Equal(t, []string{}, granted)
	})
	t.Run("resource를 더해도 인가 요청의 audience는 그대로", func(t *testing.T) {
		requested := append(make([]string, 0, 2), "app-api")
		_, registered := hydranames.Audience(consentRequest(requested, []string{mcp}), []string{mcp})
		require.True(t, registered)
		require.Equal(t, []string{"app-api", ""}, requested[:2])
	})
}
