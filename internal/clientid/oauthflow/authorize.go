package oauthflow

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
)

// HostParam은 루프백 redirect URI를 127.0.0.1 표기로 바꿔 Hydra로 보낸 인가 요청에 policy 서비스가 더하는 쿼리 매개변수다.
// 값은 클라이언트가 보낸 호스트 표기(localhost 또는 [::1])다. Hydra는 로그인·인가 뒤 브라우저를 다시 보내는 인가 요청 주소에
// 이 매개변수를 그대로 남기고, policy 서비스는 그 요청의 인가 응답 주소를 이 표기로 되돌린다.
const HostParam = "loopback_redirect_host"

// verifierParams는 Hydra가 로그인·인가 뒤 브라우저를 다시 보내는 인가 요청에 붙이는 매개변수다.
var verifierParams = []string{"login_verifier", "consent_verifier"}

// continued는 query가 Hydra가 verifier로 이어 가는 인가 요청인지다. Hydra는 각 verifier의 첫 값을 앞뒤 공백을 떼고 읽어 빈
// 값이 아니면 이어 간다. 값이 빈 값이거나 공백뿐인 verifier, 둘 이상인 verifier는 Hydra와 같게 읽는다고 할 수 없어 err다.
func continued(query url.Values) (bool, error) {
	again := false
	for _, name := range verifierParams {
		values, ok := query[name]
		switch {
		case !ok:
		case len(values) != 1:
			return false, errors.New(name + "가 여럿임")
		case strings.TrimSpace(values[0]) == "":
			return false, errors.New(name + "가 빈 값임")
		default:
			again = true
		}
	}
	return again, nil
}

// Authorize는 Hydra의 인가 엔드포인트로 가는 요청의 :path를 보고 Hydra로 넘길 때 바꿀 것을 돌려준다. 받지 않는 요청이면 *Error다.
//
// client_id 값 중 https://로 시작하는 것이 없으면 빈 Authorization이다. 있으면 client_id와 redirect_uri가 하나씩이어야 하고,
// request, request_uri가 없어야 하며, 문서를 읽은 클라이언트가 그 redirect_uri를 받아야 한다(clientid.Client.AllowsRedirectURI).
// verifierParams는 각각 없거나, 공백뿐이 아닌 값 하나여야 한다(continued).
//
// 처음 인가 요청(verifierParams가 없음)은 prompt 값에 login을 더해 Hydra가 기억한 로그인을 건너뛰지 않게 한다(OpenID Connect
// Core 1.0 3.1.2.1). none이 함께 있으면 Hydra가 login_required로 답한다. 처음 인가 요청의 redirect_uri가 localhost나 [::1]
// 표기의 루프백 http 주소이면, Hydra로 보내는 redirect_uri를 127.0.0.1 표기로 바꾸고 HostParam에 원래 표기를 담는다. 그 밖에는
// 클라이언트가 보낸 HostParam을 뺀다.
// 다시 보낸 인가 요청은 바꾸지 않고, HostParam이 있으면 원래 표기로 되돌린 redirect_uri를 같은 방법으로 확인한다.
// 표기를 바꾸는 요청의 response_mode는 없거나 query, fragment여야 한다.
func (s *Service) Authorize(ctx context.Context, path string) (Authorization, error) {
	p, rawQuery, _ := strings.Cut(path, "?")
	// Hydra가 읽는 것과 같이 읽을 수 없는 항목만 버리고 읽는다
	query, _ := url.ParseQuery(rawQuery)
	ids := query["client_id"]
	if !slices.ContainsFunc(ids, isURL) {
		return Authorization{}, nil
	}
	if len(ids) != 1 || len(query["redirect_uri"]) != 1 || len(query[HostParam]) > 1 {
		return Authorization{}, refuse(errors.New("client_id, redirect_uri가 하나가 아니거나 " + HostParam + "가 여럿임"))
	}
	if query.Has("request") || query.Has("request_uri") {
		return Authorization{}, refuse(errors.New("client_id가 https 주소인 인가 요청의 request, request_uri"))
	}
	sent := query.Get("redirect_uri")
	again, err := continued(query)
	if err != nil {
		return Authorization{}, refuse(err)
	}
	original := sent
	if again && query.Has(HostParam) {
		var ok bool
		if original, ok = restore(sent, query.Get(HostParam)); !ok {
			return Authorization{}, refuse(errors.New("되돌릴 수 없는 " + HostParam))
		}
	}
	c, err := s.client(ctx, ids[0])
	if err != nil {
		return Authorization{}, err
	}
	if !c.AllowsRedirectURI(original) {
		return Authorization{}, refuse(errors.New("client_id " + ids[0] + "의 문서에 없는 redirect_uri " + original))
	}
	hydraURI, host := toHydra(original)
	if host != "" && !slices.Contains([]string{"", "query", "fragment"}, query.Get("response_mode")) {
		return Authorization{}, refuse(errors.New("루프백 표기를 바꾸는 요청의 response_mode " + query.Get("response_mode")))
	}
	var a Authorization
	if host != "" {
		a.HydraRedirectURI, a.RedirectURI = hydraURI, original
	}
	if !again {
		query.Set("redirect_uri", hydraURI)
		query.Del(HostParam)
		if host != "" {
			query.Set(HostParam, host)
		}
		query.Set("prompt", withLogin(query.Get("prompt")))
		a.Path = p + "?" + query.Encode()
	}
	return a, nil
}

// withLogin은 prompt 값 prompt에 login을 더한 값이다. Hydra와 같이 공백 문자(U+0020) 하나로 나눈 값 중에 login이 있으면 prompt
// 그대로다.
func withLogin(prompt string) string {
	if slices.Contains(strings.Split(prompt, " "), "login") {
		return prompt
	}
	if prompt == "" {
		return "login"
	}
	return prompt + " login"
}

// toHydra는 redirect URI uri를 Hydra로 보내는 표기와, 바꿨으면 원래 호스트 표기다. localhost나 [::1] 표기의 루프백 http 주소만
// 호스트를 127.0.0.1로 바꾸고 포트와 경로는 그대로 둔다.
func toHydra(uri string) (string, string) {
	host, _, ok := clientid.LoopbackParts(uri)
	if !ok || host == hydraLoopback {
		return uri, ""
	}
	return clientid.LoopbackScheme + hydraLoopback + uri[len(clientid.LoopbackScheme)+len(host):], host
}

// restore는 Hydra로 보낸 127.0.0.1 표기의 루프백 redirect URI sent를 host(localhost 또는 [::1]) 표기로 되돌린 주소다.
func restore(sent, host string) (string, bool) {
	h, _, ok := clientid.LoopbackParts(sent)
	if !ok || h != hydraLoopback || host != "localhost" && host != "[::1]" {
		return "", false
	}
	original := clientid.LoopbackScheme + host + sent[len(clientid.LoopbackScheme+hydraLoopback):]
	back, _ := toHydra(original)
	return original, back == sent
}

// ClientRedirectURI는 Hydra로 넘긴 인가 요청 주소 requestURL(Hydra 인가 요청의 request_url)의 redirect_uri를 클라이언트가
// 보낸 표기로 되돌린 주소다. HostParam이 있으면 그 표기로 되돌린다. redirect_uri가 하나가 아니거나 되돌릴 수 없으면 ok가
// false다.
func ClientRedirectURI(requestURL string) (uri string, ok bool) {
	u, err := url.Parse(requestURL)
	if err != nil {
		return "", false
	}
	query := u.Query()
	if len(query["redirect_uri"]) != 1 || len(query[HostParam]) > 1 {
		return "", false
	}
	if !query.Has(HostParam) {
		return query.Get("redirect_uri"), true
	}
	return restore(query.Get("redirect_uri"), query.Get(HostParam))
}

// Location은 Hydra의 인가 응답 주소 location이 a.HydraRedirectURI로 시작하면(뒤가 없거나 ?, #로 이어짐) 그 부분을
// a.RedirectURI로 바꾼 주소다. 그 밖에는 location 그대로다.
func (a Authorization) Location(location string) string {
	if a.HydraRedirectURI == "" {
		return location
	}
	rest, ok := strings.CutPrefix(location, a.HydraRedirectURI)
	if !ok || rest != "" && rest[0] != '?' && rest[0] != '#' {
		return location
	}
	return a.RedirectURI + rest
}

// TokenBody는 토큰 요청 본문 body(application/x-www-form-urlencoded)의 redirect_uri를 Hydra로 보내는 표기로 바꾼 본문이다.
// client_id와 redirect_uri가 하나씩이고, client_id가 https://로 시작하며, redirect_uri가 localhost나 [::1] 표기의 루프백 http
// 주소일 때만 바꾸고, 그 밖에는 body 그대로다. 문서를 가져오지 않는다. Hydra가 redirect_uri를 인가 요청의 것과 비교한다.
func (s *Service) TokenBody(body []byte) []byte {
	form, err := url.ParseQuery(string(body))
	if err != nil || len(form["client_id"]) != 1 || !isURL(form.Get("client_id")) || len(form["redirect_uri"]) != 1 {
		return body
	}
	hydraURI, host := toHydra(form.Get("redirect_uri"))
	if host == "" {
		return body
	}
	form.Set("redirect_uri", hydraURI)
	return []byte(form.Encode())
}

// maxFormMemory는 AuthorizeForm이 멀티파트 본문을 메모리에 두는 상한이다. Hydra가 인가 요청 본문을 읽는 상한과 같다.
const maxFormMemory = 1 << 20

// AuthorizeForm은 본문이 있는 인가 요청을 본다. :path path의 쿼리와 Content-Type이 contentType인 본문 body를 Hydra와 같이 합쳐
// 읽고, client_id 값 중 https://로 시작하는 것이 있거나 읽을 수 없으면 *Error다. client_id가 https 주소인 인가 요청은 본문 없이
// 쿼리로만 받는다.
func (s *Service) AuthorizeForm(path, contentType string, body []byte) error {
	req, err := http.NewRequest(http.MethodPost, path, bytes.NewReader(body)) //nolint:noctx // 요청을 보내지 않고 본문만 읽는다
	if err != nil {
		return refuse(err)
	}
	req.Header.Set("Content-Type", contentType)
	if err := req.ParseMultipartForm(maxFormMemory); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		return refuse(err)
	}
	if slices.ContainsFunc(req.Form["client_id"], isURL) {
		return refuse(errors.New("client_id가 https 주소인 인가 요청의 본문"))
	}
	return nil
}
