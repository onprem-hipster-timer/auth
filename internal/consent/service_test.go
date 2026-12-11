package consent_test

import (
	"context"
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/consent"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/urlclient"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
	"github.com/onprem-hipster-timer/auth/internal/ory/kratosapi"
)

// fakeRequests는 인가 요청 하나(request)를 가진 Hydra 자리다. 수락·거부한 순서를 actions에 남긴다.
type fakeRequests struct {
	request string
	actions []string
}

func (f *fakeRequests) ConsentRequest(context.Context, string) (*hydraapi.OAuth2ConsentRequest, error) {
	var req hydraapi.OAuth2ConsentRequest
	err := json.Unmarshal([]byte(f.request), &req)
	return &req, err
}

func (f *fakeRequests) AcceptConsentRequest(context.Context, string, any) (string, error) {
	f.actions = append(f.actions, "accept")
	return "https://auth.example.com/oauth2/auth?accept=1", nil
}

func (f *fakeRequests) RejectConsentRequest(context.Context, string, any) (string, error) {
	f.actions = append(f.actions, "reject")
	return "https://auth.example.com/oauth2/auth?reject=1", nil
}

// fakeIdentities는 identity 하나(body, 비어 있으면 없음)를 가진 Kratos 관리 API 자리다.
type fakeIdentities struct {
	body string
}

func (f fakeIdentities) Identity(context.Context, string) (*kratosapi.Identity, bool, error) {
	if f.body == "" {
		return nil, false, nil
	}
	var identity kratosapi.Identity
	err := json.Unmarshal([]byte(f.body), &identity)
	return &identity, true, err
}

// fakeSessions는 세션 토큰 → identity id인 whoami 자리다.
type fakeSessions map[string]string

func (f fakeSessions) Session(_ context.Context, token, _ string) (*kratosapi.Session, error) {
	id, ok := f[token]
	if !ok {
		return nil, nil
	}
	return &kratosapi.Session{Identity: &kratosapi.Identity{Id: id}}, nil
}

var inactiveIdentityJSON = strings.Replace(identityJSON, `"state":"active"`, `"state":"inactive"`, 1)

func TestServiceStart(t *testing.T) {
	for _, c := range []struct {
		name   string
		skip   bool
		action string
	}{
		{"Hydra가 skip으로 답한 인가 요청은 수락한다", true, "accept"},
		{"인가 화면이 필요한 인가 요청은 인가 화면 주소가 없으면 거부한다", false, "reject"},
	} {
		t.Run(c.name, func(t *testing.T) {
			requests := &fakeRequests{request: consentRequestJSON(c.skip, false)}
			s := &consent.Service{Requests: requests, Identities: fakeIdentities{identityJSON}}
			redirect, err := s.Start(t.Context(), consent.Session{}, "c1")
			require.NoError(t, err)
			require.Equal(t, "https://auth.example.com/oauth2/auth?"+c.action+"=1", redirect)
			require.Equal(t, []string{c.action}, requests.actions)
		})
	}
}

func TestServiceDecide(t *testing.T) {
	t.Run("세션의 identity가 인가 요청의 subject와 다르면 ConsentForbidden이고 수락·거부하지 않는다", func(t *testing.T) {
		requests := &fakeRequests{request: consentRequestJSON(false, false)}
		s := &consent.Service{Requests: requests, Identities: fakeIdentities{identityJSON}, Sessions: fakeSessions{"st-other": "identity-2"}}
		_, err := s.Decide(t.Context(), consent.Session{Token: "st-other"}, "c1", true, urlclient.Choice{})
		require.ErrorIs(t, err, apierror.ConsentForbidden)
		require.Empty(t, requests.actions)
	})
	for name, identity := range map[string]string{"없으면": "", "비활성이면": inactiveIdentityJSON} {
		t.Run("수락을 골라도 subject identity가 "+name+" 거부한다", func(t *testing.T) {
			requests := &fakeRequests{request: consentRequestJSON(false, false)}
			s := &consent.Service{Requests: requests, Identities: fakeIdentities{identity}, Sessions: fakeSessions{"st-me": "identity-1"}}
			redirect, err := s.Decide(t.Context(), consent.Session{Token: "st-me"}, "c1", true, urlclient.Choice{})
			require.NoError(t, err)
			require.Equal(t, "https://auth.example.com/oauth2/auth?reject=1", redirect)
			require.Equal(t, []string{"reject"}, requests.actions)
		})
	}
}

func TestServiceRefresh(t *testing.T) {
	t.Run("subject identity가 비활성이면 IdentityInactive다", func(t *testing.T) {
		s := &consent.Service{Identities: fakeIdentities{inactiveIdentityJSON}}
		claims, err := s.Refresh(t.Context(), "identity-1")
		require.ErrorIs(t, err, apierror.IdentityInactive)
		require.Nil(t, claims)
	})
}
