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
	"time"

	"github.com/onprem-hipster-timer/auth/internal/envvar"
	"github.com/onprem-hipster-timer/auth/internal/hydra"
	"github.com/onprem-hipster-timer/auth/internal/kratosadmin"
	"github.com/onprem-hipster-timer/auth/internal/layout"
	"github.com/onprem-hipster-timer/auth/internal/outbound"
	"github.com/onprem-hipster-timer/auth/internal/whoami"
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

// UIURLFromEnv는 envvar.ConsentUIURL을 읽는다. 비어 있으면 빈 값이다. http, https 절대 주소가 아니면 이유를 한 줄로 적은
// 오류를 반환한다.
func UIURLFromEnv() (string, error) {
	value := envvar.ConsentUIURL.Value()
	if value == "" {
		return "", nil
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return "", fmt.Errorf("%s가 http, https 주소가 아님: %q", envvar.ConsentUIURL.Name, value)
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

// New는 uiURL(CONSENT_UI_URL)과 upstreams의 Hydra 관리 API(internal/hydra), Kratos 관리 API(internal/kratosadmin),
// Kratos 공개 API(internal/whoami)로 처리하는 Service다.
func New(uiURL string, upstreams Upstreams) *Service {
	client := outbound.NewClient(ConnectTimeout, RequestTimeout)
	return &Service{
		UIURL:      uiURL,
		Requests:   hydra.New(upstreams.HydraAdmin, client),
		Identities: kratosadmin.New(upstreams.KratosAdmin, client),
		Sessions:   whoami.New(upstreams.KratosPublic),
	}
}

// handler는 s의 판정을 HTTP 요청과 응답으로 잇는다.
type handler struct {
	service *Service
}

// Handler는 승인 경로, 리프레시 토큰 훅 경로(layout.RefreshHookPath), 상태 확인 경로(layout.UpstreamHealthPath)를 처리하는 핸들러다.
func (s *Service) Handler() http.Handler {
	h := &handler{service: s}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+layout.ConsentPath, h.start)
	mux.HandleFunc("POST "+layout.ConsentPath, h.decide)
	mux.HandleFunc("GET "+layout.ConsentPath+"/request", h.describe)
	mux.HandleFunc("POST "+layout.RefreshHookPath, h.refresh)
	mux.HandleFunc("GET "+layout.UpstreamHealthPath, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, `{"status":"ok"}`)
	})
	return mux
}

// start는 GET ConsentPath다.
func (h *handler) start(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), RequestTimeout)
	defer cancel()
	challenge := r.URL.Query().Get("consent_challenge")
	if challenge == "" {
		writeInvalidChallenge(w, http.StatusBadRequest)
		return
	}
	redirect, err := h.service.Start(ctx, challenge)
	if err != nil {
		writeError(w, err)
		return
	}
	http.Redirect(w, r, redirect, http.StatusSeeOther)
}

// decide는 POST ConsentPath다.
func (h *handler) decide(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), RequestTimeout)
	defer cancel()
	var body decideRequest
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if media != "application/json" || err != nil || json.Unmarshal(data, &body) != nil ||
		body.Challenge == "" || body.Accept == nil {
		writeJSON(w, http.StatusBadRequest, invalidBodyJSON)
		return
	}
	redirect, err := h.service.Decide(ctx, session(r), body.Challenge, *body.Accept)
	if err != nil {
		writeError(w, err)
		return
	}
	out, err := json.Marshal(redirectResponse{RedirectTo: redirect})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, string(out))
}

// describe는 GET ConsentPath/request다.
func (h *handler) describe(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), RequestTimeout)
	defer cancel()
	challenge := r.URL.Query().Get("consent_challenge")
	if challenge == "" {
		writeInvalidChallenge(w, http.StatusBadRequest)
		return
	}
	description, err := h.service.Describe(ctx, session(r), challenge)
	if err != nil {
		writeError(w, err)
		return
	}
	out, err := json.Marshal(description, json.Deterministic(true))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, string(out))
}

// session은 r의 X-Session-Token과 Cookie 헤더 값이다.
func session(r *http.Request) Session {
	return Session{Token: r.Header.Get("X-Session-Token"), Cookie: r.Header.Get("Cookie")}
}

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

// writeError는 err에 맞는 JSON 오류로 응답한다. ErrForbidden은 403, errUpstream이 아닌 4xx hydra.StatusError는 그 상태의
// invalid_consent_challenge, 그 밖에는 502다.
func writeError(w http.ResponseWriter, err error) {
	var status hydra.StatusError
	switch {
	case errors.Is(err, ErrForbidden):
		writeJSON(w, http.StatusForbidden, forbiddenJSON)
	case !errors.Is(err, errUpstream) && errors.As(err, &status) && status < http.StatusInternalServerError:
		writeInvalidChallenge(w, int(status))
	default:
		log.Printf("승인 요청을 처리할 수 없음: %v", err)
		writeJSON(w, http.StatusBadGateway, unavailableJSON)
	}
}

// writeInvalidChallenge는 status의 invalid_consent_challenge로 응답한다.
func writeInvalidChallenge(w http.ResponseWriter, status int) {
	writeJSON(w, status, fmt.Sprintf(invalidChallengeJSON, status, http.StatusText(status)))
}

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}
