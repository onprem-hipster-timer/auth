// Package consent는 Hydra가 로그인 뒤 브라우저를 보내는 클라이언트 승인(Hydra의 consent) 경로(layout.ConsentPath)를 처리하는 HTTP 서비스다. policy 이미지의
// consent 명령(cmd/policy consent)이 layout.ConsentHost:ConsentPort에서 실행하고, Envoy가 공개 리스너의 layout.ConsentPath와
// 그 하위 경로를 전달한다. 상태를 저장하지 않는다.
//
//   - GET ConsentPath?consent_challenge=: Hydra 관리 API에서 승인 요청을 읽는다. Hydra가 skip으로 답하거나 클라이언트의
//     skip_consent가 true이면 요청한 scope와 audience를 그대로 수락하고 Hydra가 반환한 redirect_to로 303 응답한다. 그 밖의
//     승인 요청은 UIURL이 있으면 consent_challenge를 붙인 UIURL로 303 응답하고, 없으면 access_denied로 거부한 뒤 redirect_to로
//     303 응답한다
//   - POST ConsentPath(JSON {"consent_challenge", "accept"}): 요청의 X-Session-Token이나 Cookie로 찾은 Kratos 세션의 identity가
//     승인 요청의 subject와 같을 때만 수락하거나 거부하고 200 {"redirect_to"}로 응답한다
//   - GET ConsentPath/request?consent_challenge=: POST와 같은 세션 확인 뒤 승인 화면이 보여 줄 값(client_id, client_name,
//     requested_scope, requested_access_token_audience)을 반환한다
//   - POST layout.RefreshHookPath: Hydra가 리프레시 토큰으로 토큰을 갱신할 때 호출한다(oauth2.refresh_token_hook). Envoy는 이
//     경로를 전달하지 않는다. 본문의 subject identity가 있으면 그 현재 클레임(Claims)을 200 {"session":{"access_token","id_token"}}로
//     반환하고, 없거나(Kratos 404) state가 active가 아니면 403으로 응답한다. Kratos에 닿지 않거나 Kratos가 다른 상태로 답하거나 RefreshTimeout 안에
//     끝나지 않으면 502로 응답한다. Hydra는 403에는 갱신을 access_denied로 거부하고, 502에는 두 번 더 요청한 뒤 server_error로
//     거부한다
//
// 수락은 액세스 토큰과 ID 토큰의 클레임(Claims)을 subject identity로 만든다(Kratos 관리 API). subject identity가 없거나
// state가 active가 아니면 수락 대신 access_denied로 거부하고 거부와 같이 응답한다(GET은 303, POST는 200 {"redirect_to"}).
// Hydra가 2xx가 아닌 상태로 답한 승인 요청은 그 상태의 invalid_consent_challenge로, Hydra가 5xx로 답하거나 Hydra·Kratos에
// 닿지 않거나 RequestTimeout 안에 끝나지 않으면 502로 응답한다.
package consent

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// Hydra, Kratos 호출의 시간 상한.
const (
	// ConnectTimeout은 Hydra, Kratos에 연결하는 시간의 상한이다.
	ConnectTimeout = 3 * time.Second
	// RequestTimeout은 요청 하나를 처리하며 Hydra, Kratos를 호출하는 시간 전부의 상한이다.
	RequestTimeout = 10 * time.Second
)

// maxBodyBytes는 POST 본문의 상한이다.
const maxBodyBytes = 1 << 16

// rejection은 사용자 승인이 필요한 승인 요청을 거부할 때 Hydra에 보내는 OAuth 2.0 오류다(RFC 6749 4.1.2.1).
var rejection = map[string]any{
	"error":             "access_denied",
	"error_description": "The resource owner or authorization server denied the request.",
}

// UIURLFromEnv는 policy.ConsentUIURLEnv를 읽는다. 비어 있으면 빈 값이다. http, https 절대 주소가 아니면 이유를 한 줄로 적은
// 오류를 반환한다.
func UIURLFromEnv() (string, error) {
	value := policy.ConsentUIURLEnv.Value()
	if value == "" {
		return "", nil
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return "", fmt.Errorf("%s가 http, https 주소가 아님: %q", policy.ConsentUIURLEnv.Name, value)
	}
	return value, nil
}

// Upstreams는 Service가 호출하는 주소다.
type Upstreams struct {
	HydraAdmin, KratosAdmin, KratosPublic string
}

// LocalUpstreams는 같은 네트워크 네임스페이스의 Hydra 관리 API, Kratos 관리 API, Kratos 공개 API(internal/layout)다.
func LocalUpstreams() Upstreams {
	address := func(host string, port int) string { return "http://" + net.JoinHostPort(host, strconv.Itoa(port)) }
	return Upstreams{
		HydraAdmin:   address(layout.HydraAdminHost, layout.HydraAdminPort),
		KratosAdmin:  address(layout.KratosAdminHost, layout.KratosAdminPort),
		KratosPublic: address(layout.KratosHost, layout.KratosPort),
	}
}

// Service는 승인 경로를 처리한다.
type Service struct {
	// UIURL은 사용자 승인이 필요한 승인 요청에서 브라우저를 보낼 화면 주소다. 비어 있으면 그런 승인 요청은 거부한다
	UIURL     string
	upstreams Upstreams
	sessions  *policy.SessionLookup
	client    *http.Client
	timeout   time.Duration
}

// New는 uiURL(CONSENT_UI_URL)과 upstreams로 처리하는 Service다.
func New(uiURL string, upstreams Upstreams) *Service {
	return &Service{
		UIURL:     uiURL,
		upstreams: upstreams,
		sessions:  policy.NewSessionLookup(upstreams.KratosPublic),
		client: &http.Client{
			Transport:     &http.Transport{DialContext: (&net.Dialer{Timeout: ConnectTimeout}).DialContext},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		timeout: RequestTimeout,
	}
}

// Handler는 승인 경로, 리프레시 토큰 훅 경로(layout.RefreshHookPath), 상태 확인 경로(layout.UpstreamHealthPath)를 처리하는 핸들러다.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+layout.ConsentPath, s.start)
	mux.HandleFunc("POST "+layout.ConsentPath, s.decide)
	mux.HandleFunc("GET "+layout.ConsentPath+"/request", s.describe)
	mux.HandleFunc("POST "+layout.RefreshHookPath, s.refresh)
	mux.HandleFunc("GET "+layout.UpstreamHealthPath, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, `{"status":"ok"}`)
	})
	return mux
}

// consentRequest는 Hydra 관리 API의 승인 요청 중 Service가 읽는 값이다.
type consentRequest struct {
	Challenge         string   `json:"challenge"`
	Subject           string   `json:"subject"`
	Skip              bool     `json:"skip"`
	RequestedScope    []string `json:"requested_scope"`
	RequestedAudience []string `json:"requested_access_token_audience"`
	Client            struct {
		ClientID    string `json:"client_id"`
		ClientName  string `json:"client_name"`
		SkipConsent bool   `json:"skip_consent"`
	} `json:"client"`
}

// start는 GET ConsentPath다.
func (s *Service) start(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), s.timeout)
	defer cancel()
	challenge := r.URL.Query().Get("consent_challenge")
	if challenge == "" {
		writeError(w, statusError(http.StatusBadRequest))
		return
	}
	req, err := s.consentRequest(ctx, challenge)
	if err != nil {
		writeError(w, err)
		return
	}
	var redirect string
	switch {
	case req.Skip || req.Client.SkipConsent:
		redirect, err = s.accept(ctx, req)
	case s.UIURL != "":
		redirect, err = withChallenge(s.UIURL, challenge)
	default:
		redirect, err = s.reject(ctx, challenge)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	http.Redirect(w, r, redirect, http.StatusSeeOther)
}

// decide는 POST ConsentPath다.
func (s *Service) decide(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), s.timeout)
	defer cancel()
	var body struct {
		Challenge string `json:"consent_challenge"`
		Accept    *bool  `json:"accept"`
	}
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if media != "application/json" || err != nil || json.Unmarshal(data, &body) != nil ||
		body.Challenge == "" || body.Accept == nil {
		writeJSON(w, http.StatusBadRequest, invalidBodyJSON)
		return
	}
	req, err := s.authorized(ctx, r, body.Challenge)
	if err != nil {
		writeError(w, err)
		return
	}
	var redirect string
	if *body.Accept {
		redirect, err = s.accept(ctx, req)
	} else {
		redirect, err = s.reject(ctx, body.Challenge)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	out, err := json.Marshal(map[string]string{"redirect_to": redirect})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, string(out))
}

// describe는 GET ConsentPath/request다.
func (s *Service) describe(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), s.timeout)
	defer cancel()
	challenge := r.URL.Query().Get("consent_challenge")
	if challenge == "" {
		writeError(w, statusError(http.StatusBadRequest))
		return
	}
	req, err := s.authorized(ctx, r, challenge)
	if err != nil {
		writeError(w, err)
		return
	}
	out, err := json.Marshal(map[string]any{
		"client_id":                       req.Client.ClientID,
		"client_name":                     req.Client.ClientName,
		"requested_scope":                 nonNil(req.RequestedScope),
		"requested_access_token_audience": nonNil(req.RequestedAudience),
	}, json.Deterministic(true))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, string(out))
}

// authorized는 challenge의 승인 요청이다. r의 X-Session-Token이나 Cookie로 찾은 세션의 identity가 승인 요청의 subject가
// 아니면(세션이 없는 경우 포함) errForbidden이다.
func (s *Service) authorized(ctx context.Context, r *http.Request, challenge string) (consentRequest, error) {
	token, cookie := r.Header.Get("X-Session-Token"), r.Header.Get("Cookie")
	if token == "" && cookie == "" {
		return consentRequest{}, errForbidden
	}
	identityID, err := s.sessions.IdentityID(ctx, token, cookie)
	if err != nil {
		return consentRequest{}, err
	}
	req, err := s.consentRequest(ctx, challenge)
	if err != nil {
		return consentRequest{}, err
	}
	if identityID == "" || identityID != req.Subject {
		return consentRequest{}, errForbidden
	}
	return req, nil
}

func (s *Service) consentRequest(ctx context.Context, challenge string) (consentRequest, error) {
	var req consentRequest
	err := s.call(ctx, http.MethodGet, s.hydraConsent("", challenge), nil, &req)
	return req, err
}

// accept는 req를 요청한 scope와 audience, subject identity의 클레임으로 수락하고 redirect_to를 반환한다. subject identity가
// 없거나(Kratos 404) state가 active가 아니면 수락하지 않고 reject로 거부한다.
func (s *Service) accept(ctx context.Context, req consentRequest) (string, error) {
	identity, err := s.identity(ctx, req.Subject)
	var status statusError
	switch {
	case errors.As(err, &status) && status == http.StatusNotFound, err == nil && identity.State != "active":
		// 리프레시 토큰 훅(refresh)과 같은 조건으로, 토큰을 갱신할 수 없는 identity에는 처음부터 발급하지 않는다
		return s.reject(ctx, req.Challenge)
	case err != nil:
		// identity를 읽지 못한 것은 승인 요청의 문제가 아니다
		return "", errors.Join(errUpstream, err)
	}
	claims := Claims(identity)
	return s.redirect(ctx, s.hydraConsent("/accept", req.Challenge), map[string]any{
		"grant_scope":                 nonNil(req.RequestedScope),
		"grant_access_token_audience": nonNil(req.RequestedAudience),
		"session":                     map[string]any{"access_token": claims, "id_token": claims},
	})
}

// identity는 Kratos 관리 API에서 읽은 id의 identity다.
func (s *Service) identity(ctx context.Context, id string) (Identity, error) {
	var identity Identity
	err := s.call(ctx, http.MethodGet, s.upstreams.KratosAdmin+"/admin/identities/"+url.PathEscape(id), nil, &identity)
	return identity, err
}

// reject는 challenge의 승인 요청을 access_denied로 거부하고 redirect_to를 반환한다.
func (s *Service) reject(ctx context.Context, challenge string) (string, error) {
	return s.redirect(ctx, s.hydraConsent("/reject", challenge), rejection)
}

// redirect는 Hydra 관리 API의 address에 body를 PUT하고 응답의 redirect_to를 반환한다.
func (s *Service) redirect(ctx context.Context, address string, body any) (string, error) {
	var out struct {
		RedirectTo string `json:"redirect_to"`
	}
	if err := s.call(ctx, http.MethodPut, address, body, &out); err != nil {
		return "", err
	}
	if out.RedirectTo == "" {
		return "", errors.Join(errUpstream, errors.New("redirect_to가 없음"))
	}
	return out.RedirectTo, nil
}

// hydraConsent는 Hydra 관리 API의 승인 요청 주소 뒤에 action(빈 값, /accept, /reject)을 붙이고 challenge를 쿼리 문자열로 담은 주소다.
func (s *Service) hydraConsent(action, challenge string) string {
	return s.upstreams.HydraAdmin + "/admin/oauth2/auth/requests/consent" + action + "?" +
		url.Values{"consent_challenge": {challenge}}.Encode()
}

// call은 address에 body(nil이 아니면 JSON)를 method로 보내고 2xx 응답 본문을 out에 읽는다. 2xx가 아니면 statusError다.
func (s *Service) call(ctx context.Context, method, address string, body, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = strings.NewReader(string(data))
	}
	req, err := http.NewRequestWithContext(ctx, method, address, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		return statusError(resp.StatusCode)
	}
	return json.Unmarshal(data, out)
}

// withChallenge는 address의 쿼리 문자열에 consent_challenge를 더한 주소다.
func withChallenge(address, challenge string) (string, error) {
	u, err := url.Parse(address)
	if err != nil {
		return "", err
	}
	query := u.Query()
	query.Set("consent_challenge", challenge)
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func nonNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// statusError는 Hydra 관리 API가 승인 요청에 답한 2xx가 아닌 상태다.
type statusError int

func (e statusError) Error() string { return "Hydra 응답 " + strconv.Itoa(int(e)) }

var (
	errForbidden = errors.New("승인 요청의 subject와 다른 세션")
	errUpstream  = errors.New("승인 요청을 처리할 Hydra, Kratos 응답을 사용할 수 없음")
)

// 응답 본문.
const (
	invalidBodyJSON = `{"error":{"id":"invalid_request_body","code":400,"status":"Bad Request",` +
		`"reason":"요청 본문을 읽을 수 없습니다."}}`
	forbiddenJSON = `{"error":{"id":"consent_forbidden","code":403,"status":"Forbidden",` +
		`"reason":"이 세션으로는 승인 요청을 처리할 수 없습니다."}}`
	invalidChallengeJSON = `{"error":{"id":"invalid_consent_challenge","code":%d,"status":"%s",` +
		`"reason":"승인 요청을 찾을 수 없습니다."}}`
	unavailableJSON      = `{"detail":"Authentication service unavailable"}`
	identityNotFoundJSON = `{"error":{"id":"identity_not_found","code":403,"status":"Forbidden",` +
		`"reason":"토큰의 subject인 identity가 없습니다."}}`
	identityInactiveJSON = `{"error":{"id":"identity_inactive","code":403,"status":"Forbidden",` +
		`"reason":"토큰의 subject인 identity가 비활성 상태입니다."}}`
)

// writeError는 err에 맞는 JSON 오류로 응답한다. errForbidden은 403, errUpstream이 아닌 4xx statusError는 그 상태의
// invalid_consent_challenge, 그 밖에는 502다.
func writeError(w http.ResponseWriter, err error) {
	var status statusError
	switch {
	case errors.Is(err, errForbidden):
		writeJSON(w, http.StatusForbidden, forbiddenJSON)
	case !errors.Is(err, errUpstream) && errors.As(err, &status) && status < http.StatusInternalServerError:
		writeJSON(w, int(status), fmt.Sprintf(invalidChallengeJSON, int(status), http.StatusText(int(status))))
	default:
		log.Printf("승인 요청을 처리할 수 없음: %v", err)
		writeJSON(w, http.StatusBadGateway, unavailableJSON)
	}
}

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}
