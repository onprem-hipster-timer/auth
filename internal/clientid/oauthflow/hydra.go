package oauthflow

import (
	"encoding/json/v2"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/tempclaudecoderedirect"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
)

const lastReadKey = "document_last_success_at"

// metadataOf는 다른 항목을 그대로 두고 등록 값을 바꿀 수 있도록 복사한 metadata다.
func metadataOf(h hydraapi.OAuth2Client) map[string]any {
	m, _ := value(h.Metadata).(map[string]any)
	if m == nil {
		return map[string]any{}
	}
	return maps.Clone(m)
}

func lastRead(h hydraapi.OAuth2Client) time.Time {
	m, _ := value(h.Metadata).(map[string]any)
	raw, _ := m[lastReadKey].(string)
	at, _ := time.Parse(time.RFC3339Nano, raw)
	return at
}

// hydraClient는 c와 같은 Hydra 클라이언트다. redirect URI와 로그아웃 후 주소는 문서의 글자 그대로 등록하고, 포트 없는 localhost
// redirect URI에는 127.0.0.1 표기를 더한다(tempclaudecoderedirect.Registered). private_key_jwt의 키는 Hydra가 Envoy의 클라이언트 정보
// 리스너로 가져온다(clientid.ListenerURL). scope는 settings.Scope다. Hydra는 클라이언트의 scope에 없는 scope를 요청한 인가 요청을
// 받지 않는다. audience는 settings.Resources다.
func hydraClient(c clientid.Client, settings clientconfig.Settings, metadata map[string]any) hydraapi.OAuth2Client {
	return hydraapi.OAuth2Client{
		ClientId:                    &c.ID,
		ClientName:                  &c.Name,
		Owner:                       ptr(Owner),
		RedirectUris:                ptr(tempclaudecoderedirect.Registered(c.RedirectURIs)),
		PostLogoutRedirectUris:      optionalList(c.PostLogoutRedirectURIs),
		GrantTypes:                  ptr(slices.Clone(c.GrantTypes)),
		ResponseTypes:               &[]string{"code"},
		TokenEndpointAuthMethod:     &c.Auth.Method,
		TokenEndpointAuthSigningAlg: optional(c.Auth.SigningAlg),
		JwksUri:                     optional(clientid.ListenerURL(clientid.Listener(), c.Auth.KeysURI)),
		Scope:                       ptr(strings.Join(settings.Scope(), " ")),
		Audience:                    ptr(append([]string{}, settings.Resources...)),
		Metadata:                    ptr[any](metadata),
	}
}

// NewDomainOf는 Hydra 클라이언트의 metadata에 적은 MetadataNewDomain 값이다. 없으면 NewDomainUnknown이다.
func NewDomainOf(metadata any) string {
	m, _ := metadata.(map[string]any)
	switch v, _ := m[MetadataNewDomain].(string); v {
	case NewDomainYes, NewDomainNo:
		return v
	}
	return NewDomainUnknown
}

// optional은 s의 주소다. s가 비어 있으면 nil이다.
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// optionalList는 list의 주소다. list가 비어 있으면 nil이다.
func optionalList(list []string) *[]string {
	if len(list) == 0 {
		return nil
	}
	return &list
}

func ptr[T any](v T) *T { return &v }

// value는 p가 가리키는 값이다. p가 nil이면 빈 값이다.
func value[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// fingerprint는 Hydra 클라이언트 h 중 hydraClient가 정하는 필드의 값이다.
func fingerprint(h hydraapi.OAuth2Client) string {
	out, _ := json.Marshal(hydraapi.OAuth2Client{ //nolint:errchkjson // 문자열과 문자열 목록만 담아 실패하지 않는다
		ClientId: h.ClientId, ClientName: h.ClientName, Owner: h.Owner, RedirectUris: h.RedirectUris,
		GrantTypes: h.GrantTypes, ResponseTypes: h.ResponseTypes, TokenEndpointAuthMethod: h.TokenEndpointAuthMethod,
		TokenEndpointAuthSigningAlg: optional(value(h.TokenEndpointAuthSigningAlg)), JwksUri: optional(value(h.JwksUri)),
		PostLogoutRedirectUris: optionalList(value(h.PostLogoutRedirectUris)),
		Scope:                  h.Scope, Audience: ptr(append([]string{}, value(h.Audience)...)),
		Metadata: ptr[any](map[string]any{MetadataNewDomain: NewDomainOf(value(h.Metadata))}),
	})
	return string(out)
}
