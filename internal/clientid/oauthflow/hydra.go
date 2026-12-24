package oauthflow

import (
	"encoding/json/v2"
	"slices"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
)

// hydraLoopback은 Hydra 클라이언트에 등록하고 Hydra로 보내는 루프백 redirect URI의 호스트 표기다. Hydra는 127.0.0.1로 등록한
// 루프백 redirect URI만 포트를 가리지 않고 받는다.
const hydraLoopback = "127.0.0.1"

// hydraClient는 c와 같고 keys를 담은 Hydra 클라이언트다. Hydra가 jwks_uri로 요청하지 않도록 jwks_uri는 담지 않는다. 루프백 redirect
// URI는 포트 없이 127.0.0.1 표기로 한 번씩 등록한다. scope는 settings.Scope다. Hydra는 클라이언트의 scope에 없는 scope를 요청한
// 인가 요청을 받지 않는다. audience는 settings.Resources다. metadata의 MetadataNewDomain은 newDomain이다.
func hydraClient(
	c clientid.Client, keys []hydraapi.JsonWebKey, settings clientconfig.Settings, newDomain string,
) hydraapi.OAuth2Client {
	var uris []string
	for _, r := range c.RedirectURIs {
		uri := r.URI
		if _, path, ok := clientid.LoopbackParts(r.URI); ok {
			uri = clientid.LoopbackScheme + hydraLoopback + path
		}
		if !slices.Contains(uris, uri) {
			uris = append(uris, uri)
		}
	}
	return hydraapi.OAuth2Client{
		ClientId:                    &c.ID,
		ClientName:                  &c.Name,
		Owner:                       ptr(Owner),
		RedirectUris:                &uris,
		PostLogoutRedirectUris:      optionalList(c.PostLogoutRedirectURIs),
		GrantTypes:                  ptr(slices.Clone(c.GrantTypes)),
		ResponseTypes:               &[]string{"code"},
		TokenEndpointAuthMethod:     &c.Auth.Method,
		TokenEndpointAuthSigningAlg: optional(c.Auth.SigningAlg),
		Jwks:                        keySet(keys),
		Scope:                       ptr(strings.Join(settings.Scope(), " ")),
		Audience:                    ptr(append([]string{}, settings.Resources...)),
		Metadata:                    ptr[any](map[string]any{MetadataNewDomain: newDomain}),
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

// keySet은 keys를 담은 키 집합이다. keys가 비어 있으면 nil이다.
func keySet(keys []hydraapi.JsonWebKey) *hydraapi.JsonWebKeySet {
	if len(keys) == 0 {
		return nil
	}
	return &hydraapi.JsonWebKeySet{Keys: &keys}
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

// fingerprint는 Hydra 클라이언트 h 중 hydraClient가 정하는 필드의 값이다. hydraClient가 비워 두는 jwks_uri도 본다.
func fingerprint(h hydraapi.OAuth2Client) string {
	out, _ := json.Marshal(hydraapi.OAuth2Client{ //nolint:errchkjson // 문자열과 목록만 담아 실패하지 않는다
		ClientId: h.ClientId, ClientName: h.ClientName, Owner: h.Owner, RedirectUris: h.RedirectUris,
		GrantTypes: h.GrantTypes, ResponseTypes: h.ResponseTypes, TokenEndpointAuthMethod: h.TokenEndpointAuthMethod,
		TokenEndpointAuthSigningAlg: optional(value(h.TokenEndpointAuthSigningAlg)), JwksUri: optional(value(h.JwksUri)),
		Jwks:                   keySet(value(value(h.Jwks).Keys)),
		PostLogoutRedirectUris: optionalList(value(h.PostLogoutRedirectUris)),
		Scope:                  h.Scope, Audience: ptr(append([]string{}, value(h.Audience)...)),
		Metadata: ptr[any](map[string]any{MetadataNewDomain: NewDomainOf(value(h.Metadata))}),
	})
	return string(out)
}
