package oauthflow

import (
	"encoding/json/v2"
	"net"
	"slices"
	"strconv"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
)

// hydraLoopback은 Hydra 클라이언트에 등록하고 Hydra로 보내는 루프백 redirect URI의 호스트 표기다. Hydra는 127.0.0.1로 등록한
// 루프백 redirect URI만 포트를 가리지 않고 받는다.
const hydraLoopback = "127.0.0.1"

// hydraClient는 c와 같은 Hydra 클라이언트다. private_key_jwt의 키는 Hydra가 Envoy 클라이언트 정보 리스너를
// 거쳐 가져온다(listenerKeysURI). 루프백 redirect URI는 포트 없이
// 127.0.0.1 표기로 한 번씩 등록한다. scope는 settings.Scope다. Hydra는 클라이언트의 scope에 없는 scope를 요청한 인가 요청을 받지
// 않는다. audience는 settings.Resources다. metadata의 MetadataNewDomain은 newDomain이다.
func hydraClient(c clientid.Client, settings clientconfig.Settings, newDomain string) hydraapi.OAuth2Client {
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
		JwksUri:                     optional(listenerKeysURI(c.Auth.KeysURI)),
		Scope:                       ptr(strings.Join(settings.Scope(), " ")),
		Audience:                    ptr(append([]string{}, settings.Resources...)),
		Metadata:                    ptr[any](map[string]any{MetadataNewDomain: newDomain}),
	}
}

// keysListener는 Hydra가 클라이언트의 키를 요청하는 Envoy 클라이언트 정보 리스너(internal/config/envoyconfig)의 주소다.
var keysListener = "http://" +
	net.JoinHostPort(layout.ClientMetadataListenHost, strconv.Itoa(layout.ClientMetadataListenPort)) + "/"

// listenerKeysURI는 문서의 jwks_uri(https://<호스트>[:포트]<경로>?<쿼리>)를 요청하는 클라이언트 정보 리스너의 주소
// (keysListener<호스트>[:포트]<경로>?<쿼리>)다. 호스트는 소문자로 바꾸고 빈 경로는 /로 적으며, 그 밖은 글자 그대로다. uri가 비어 있으면 빈
// 문자열이다.
func listenerKeysURI(uri string) string {
	rest, ok := strings.CutPrefix(uri, "https://")
	if !ok {
		return ""
	}
	end := strings.IndexAny(rest, "/?")
	if end < 0 {
		end = len(rest)
	}
	host, target := strings.ToLower(rest[:end]), rest[end:]
	if !strings.HasPrefix(target, "/") {
		target = "/" + target
	}
	return keysListener + host + target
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
