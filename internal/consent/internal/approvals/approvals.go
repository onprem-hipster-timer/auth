// Package approvals는 인가 서비스(internal/consent)의 layout.ApprovalsPath 요청을 처리한다. Hydra의 인가 세션(사용자가 수락한
// 인가)을 사용자가 승인한 클라이언트 목록으로 바꿔 보여 주고(List), 한 클라이언트에 준 승인을 철회한다(Withdraw).
package approvals

import (
	"cmp"
	"slices"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/urlclient"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydranames"
)

// List는 한 사용자의 인가 세션 sessions를 클라이언트마다 하나로 묶은 목록이고, 마지막으로 승인한 시각이 늦은 순서다. 승인한
// scope는 그 클라이언트의 승인 전부를 합쳐 표준 이름으로 바꾼 것(hydranames.StandardScopes)이고, 이름과 Metadata는 마지막 승인의
// 인가 요청으로 정한다. skip_consent인 클라이언트는 인가 화면 없이 수락하므로 넣지 않는다. 인가 요청을 읽을 수 없으면(urlclient.Describe) err다.
func List(sessions []hydraapi.OAuth2ConsentSession, settings clientconfig.Settings) ([]Approval, error) {
	latest := map[string]hydraapi.OAuth2ConsentSession{}
	scopes := map[string][]string{}
	for _, c := range sessions {
		req := value(c.ConsentRequest)
		client := value(req.Client)
		id := value(client.ClientId)
		if id == "" || value(client.SkipConsent) && !urlclient.Is(&req) {
			continue
		}
		scopes[id] = append(scopes[id], value(c.GrantScope)...)
		if prev, ok := latest[id]; !ok || value(c.HandledAt).After(value(prev.HandledAt)) {
			latest[id] = c
		}
	}
	out := []Approval{}
	for id, c := range latest {
		a, err := approval(c, scopes[id], settings)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	slices.SortFunc(out, func(a, b Approval) int {
		return cmp.Or(b.HandledAt.Compare(a.HandledAt), cmp.Compare(a.ClientID, b.ClientID))
	})
	return out, nil
}

// approval은 마지막 승인 c와 그 클라이언트에 준 scope 전부 granted의 목록 항목이다.
func approval(c hydraapi.OAuth2ConsentSession, granted []string, settings clientconfig.Settings) (Approval, error) {
	req := value(c.ConsentRequest)
	client := value(req.Client)
	out := Approval{
		ClientID: value(client.ClientId), ClientName: value(client.ClientName),
		GrantedScope: hydranames.StandardScopes(granted), HandledAt: value(c.HandledAt),
	}
	if !urlclient.Is(&req) {
		return out, nil
	}
	d, err := urlclient.Describe(&req, settings)
	if err != nil {
		return Approval{}, err
	}
	out.Metadata = &Metadata{
		Trusted: d.Trusted, ClientIDHost: d.ClientIDHost, DeclaredName: d.DeclaredName,
		ReadGranted:  slices.Contains(granted, settings.ReadScope),
		WriteGranted: slices.Contains(granted, settings.WriteScope),
		OptInGranted: urlclient.Among(settings.OptInScopes, granted),
	}
	if !d.Trusted {
		out.ClientName = ""
	}
	return out, nil
}

// value는 p가 가리키는 값이다. p가 nil이면 빈 값이다.
func value[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
