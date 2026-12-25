// Package tempclaudecoderedirect는 client_id가 https 주소인 클라이언트가 문서에 포트 없이 적은 localhost redirect URI를 인가
// 요청의 포트와 상관없이 받게 한다. Claude Code가 이 모양의 문서를 공개하고 실행할 때마다 다른 포트로 인가를 요청한다. Hydra는 IP
// 주소로 적은 루프백 redirect URI만 포트를 가리지 않으므로, Hydra에는 127.0.0.1 표기를 등록하고(Registered) 인가
// 요청(Authorize)과 토큰 요청(TokenBody)을 그 표기로 바꿔 보낸 뒤 인가 응답을 localhost 표기로 되돌린다(Authorization.Location).
// 그 밖의 redirect URI는 바꾸지 않는다.
//
// Deprecated: Hydra가 포트 없이 등록한 localhost redirect URI를 인가 요청의 포트와 상관없이 받으면 이 패키지를 지운다. Ory Network와
// Ory Enterprise License의 v26.4.24에 들어간 동작이고 다음 공개 릴리스에 포함된다
// (https://changelog.ory.com/announcements/ory-hydra-ory-kratos-ory-keto-v26-4-24-released).
package tempclaudecoderedirect

import (
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// HostParam은 redirect_uri를 127.0.0.1 표기로 바꿔 Hydra로 보낸 인가 요청에 더하는 쿼리 매개변수다. 값은 언제나 localhost다.
// Hydra는 로그인·인가 뒤 브라우저를 다시 보내는 인가 요청 주소에 이 매개변수를 그대로 남긴다.
const HostParam = "loopback_redirect_host"

// origin은 클라이언트가 보내는 표기, hydraOrigin은 Hydra로 보내는 표기의 앞부분이다.
const (
	host        = "localhost"
	origin      = "http://" + host   // NOSONAR go:S5332 루프백 redirect URI는 http 주소다.
	hydraOrigin = "http://127.0.0.1" // NOSONAR go:S5332 루프백 redirect URI는 http 주소다.
)

// Registered는 문서의 redirect URI uris와 함께, 포트 없는 localhost 주소마다 127.0.0.1 표기를 더한 목록이다. 이미 있는 주소는
// 다시 더하지 않는다.
func Registered(uris []string) []string {
	out := slices.Clone(uris)
	for _, uri := range uris {
		path, ok := strings.CutPrefix(uri, origin+"/")
		if hydraURI := hydraOrigin + "/" + path; ok && !slices.Contains(out, hydraURI) {
			out = append(out, hydraURI)
		}
	}
	return out
}

// toHydra는 포트를 적은 localhost 주소 uri를 uris의 포트 없는 localhost 주소가 받으면 Hydra로 보내는 표기다. uris에 uri가 글자
// 그대로 있으면 바꾸지 않아도 Hydra가 받으므로 ok가 false다. uris는 문서의 redirect URI이고 쿼리와 프래그먼트가 없다.
func toHydra(uri string, uris []string) (hydraURI string, ok bool) {
	rest, ported := strings.CutPrefix(uri, origin+":")
	port, path, hasPath := strings.Cut(rest, "/")
	if !ported || !hasPath || !validPort(port) || slices.Contains(uris, uri) || !slices.Contains(uris, origin+"/"+path) {
		return "", false
	}
	return hydraOrigin + ":" + rest, true
}

// validPort는 port가 1~65535를 0으로 시작하지 않게 적은 수이면 true다.
func validPort(port string) bool {
	_, err := strconv.ParseUint(port, 10, 16)
	return err == nil && port[0] != '0'
}

// Authorization은 인가 요청 하나를 Hydra로 넘길 때 바꿀 것이다. 빈 값이면 바꾸지 않는다.
type Authorization struct {
	// Path가 비어 있지 않으면 Hydra로 보내는 :path다
	Path string
	// hydraRedirectURI가 비어 있지 않으면 이 주소로 가는 인가 응답을 redirectURI로 되돌린다(Location)
	hydraRedirectURI, redirectURI string
}

// Authorize는 문서의 redirect URI가 uris인 클라이언트의 인가 요청 :path를 Hydra로 넘길 때 바꿀 것이다. redirect_uri를 바꾸는
// 요청에는 HostParam을 더한다. HostParam이 이미 있는 요청은 이 함수가 바꾼 모양과 같아야 한다. 바꾸는 요청의 response_mode는
// 없거나 query, fragment여야 한다. 조건에 맞지 않는 요청이면 오류다.
func Authorize(path string, uris []string) (Authorization, error) {
	p, rawQuery, _ := strings.Cut(path, "?")
	// Hydra가 읽는 것과 같이 읽을 수 없는 항목만 버리고 읽는다
	query, _ := url.ParseQuery(rawQuery)
	sent, original := query.Get("redirect_uri"), ClientRedirectURI(query)
	hydraURI, ok := toHydra(original, uris)
	if query.Has(HostParam) && (!ok || hydraURI != sent || len(query[HostParam]) != 1) {
		return Authorization{}, errors.New("되돌릴 수 없는 " + HostParam)
	}
	if !ok {
		return Authorization{}, nil
	}
	if mode := query.Get("response_mode"); !slices.Contains([]string{"", "query", "fragment"}, mode) {
		return Authorization{}, errors.New("localhost redirect_uri를 바꾸는 요청의 response_mode " + mode)
	}
	a := Authorization{hydraRedirectURI: hydraURI, redirectURI: original}
	if sent != hydraURI {
		query.Set("redirect_uri", hydraURI)
		query.Set(HostParam, host)
		a.Path = p + "?" + query.Encode()
	}
	return a, nil
}

// ClientRedirectURI는 Hydra로 넘긴 인가 요청의 쿼리 query에서 클라이언트가 보낸 표기로 읽은 redirect_uri다.
func ClientRedirectURI(query url.Values) string {
	sent := query.Get("redirect_uri")
	if rest, ok := strings.CutPrefix(sent, hydraOrigin+":"); ok && query.Get(HostParam) == host {
		return origin + ":" + rest
	}
	return sent
}

// Location은 Hydra의 인가 응답 주소 location이 Hydra로 보낸 redirect URI이면(뒤가 없거나 ?, #로 이어짐) 그 부분을 클라이언트가
// 보낸 redirect URI로 되돌린 주소다. 그 밖에는 location 그대로다.
func (a Authorization) Location(location string) string {
	rest, ok := strings.CutPrefix(location, a.hydraRedirectURI)
	if a.hydraRedirectURI == "" || !ok || rest != "" && rest[0] != '?' && rest[0] != '#' {
		return location
	}
	return a.redirectURI + rest
}

// TokenBody는 토큰 요청 본문 body(application/x-www-form-urlencoded)의 redirect_uri를 인가 요청과 같은 규칙으로 바꾼 본문이다. 바꿀
// 것이 없으면 body 그대로다. uris는 클라이언트의 redirect URI를 돌려주며, redirect_uri가 포트를 적은 localhost 주소일 때만 부른다.
func TokenBody(body []byte, uris func() []string) []byte {
	form, err := url.ParseQuery(string(body))
	if err != nil || len(form["redirect_uri"]) != 1 || !strings.HasPrefix(form.Get("redirect_uri"), origin+":") {
		return body
	}
	hydraURI, ok := toHydra(form.Get("redirect_uri"), uris())
	if !ok {
		return body
	}
	form.Set("redirect_uri", hydraURI)
	return []byte(form.Encode())
}
