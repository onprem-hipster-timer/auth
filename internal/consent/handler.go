// Package consent는 Hydra가 로그인 뒤 브라우저를 보내는 인가(Hydra의 consent) 경로(layout.ConsentPath)와 로그아웃 요청에서
// 브라우저를 보내는 로그아웃 경로(layout.LogoutPath)를 처리하는 HTTP 서비스다. policy 이미지의
// consent 명령(cmd/policy consent)이 layout.ConsentHost:ConsentPort에서 실행하고, Envoy가 공개 리스너의 layout.ConsentPath와
// 그 하위 경로를 전달한다. 상태를 저장하지 않는다.
//
//   - GET ConsentPath?consent_challenge=: Hydra 관리 API에서 인가 요청을 읽는다. 클라이언트에 audience로 등록되지 않은
//     resource가 있으면 invalid_target으로 거부한 뒤 redirect_to로 303 응답한다. Hydra가 skip으로 답하거나 클라이언트의
//     skip_consent가 true이면 요청한 scope와 audience(resource 포함)로 수락하고 Hydra가 반환한 redirect_to로 303 응답한다. 그 밖의
//     인가 요청은 UIURL이 있으면 consent_challenge를 붙인 UIURL로 303 응답하고, 없으면 access_denied로 거부한 뒤 redirect_to로
//     303 응답한다
//   - POST ConsentPath(JSON {"consent_challenge", "accept"}): 요청의 X-Session-Token이나 Cookie로 찾은 Kratos 세션의 identity가
//     인가 요청의 subject와 같을 때만 수락하거나 거부하고 200 {"redirect_to"}로 응답한다
//   - client_id가 https 주소인 클라이언트의 인가 요청은 GET과 POST 모두 요청의 세션이 회원인 subject의 세션이고 2단계
//     인증(totp, lookup_secret)을 거친 AAL2 세션(urlclient.SecondFactorDone)일 때만 수락한다. SecondFactorExempt에 있는
//     identity의 세션에는 2단계 인증을 요구하지 않는다
//   - GET ConsentPath/request?consent_challenge=: POST와 같은 세션 확인 뒤 인가 화면이 보여 줄 값(client_id, client_name,
//     requested_scope, requested_access_token_audience)을 반환한다
//   - GET layout.ApprovalsPath, DELETE layout.ApprovalsPath: 요청의 X-Session-Token이나 Cookie로 찾은 Kratos 세션의 사용자가 승인한
//     클라이언트의 목록을 반환하고, 본문(JSON {"client_id"})의 클라이언트에 준 승인을 철회한다(internal/consent/internal/approvals)
//   - 인가 요청을 수락하거나(화면 없는 수락 포함) 승인을 철회하면 Records에 계정 접근 기록 한 줄을 쓴다(internal/consent/internal/accessrecord)
//   - GET layout.LogoutPath?logout_challenge=: Hydra 관리 API에서 로그아웃 요청을 읽는다. 클라이언트가 id_token_hint로 시작한
//     요청(rp_initiated)은 수락하고 Hydra가 반환한 redirect_to로 303 응답한다. 그 밖의 요청은 거부하고 400
//     id_token_hint_required로 응답한다. client_id가 https 주소인 클라이언트가 id_token_hint로 시작한 요청은 UIURL이 있으면
//     logout_challenge를 붙인 UIURL로 303 응답하고, 없으면 거부하고 403 logout_not_allowed로 응답한다
//   - GET layout.LogoutPath/request?logout_challenge=, POST layout.LogoutPath(JSON {"logout_challenge", "accept"}):
//     UIURL로 보낸 로그아웃 요청의 화면 값(client_id, client_name, client_id_metadata)을 반환하고, 사용자의 결정대로 수락해 200
//     {"redirect_to"}나 거부해 204로 응답한다. 요청의 세션이 로그아웃 요청의 subject의 세션일 때만 답한다
//   - POST layout.RefreshHookPath: Hydra가 리프레시 토큰으로 토큰을 갱신할 때 호출한다(oauth2.refresh_token_hook). Envoy는 이
//     경로를 전달하지 않는다. 본문의 subject identity가 있으면 그 현재 클레임(Claims)을 200 {"session":{"access_token","id_token"}}로
//     반환하고, 없거나(Kratos 404) state가 active가 아니면 403으로 응답한다. Kratos에 닿지 않거나 Kratos가 다른 상태로 답하거나 RefreshTimeout 안에
//     끝나지 않으면 502로 응답한다. Hydra는 403에는 갱신을 access_denied로 거부하고, 502에는 두 번 더 요청한 뒤 server_error로
//     거부한다
//   - GET layout.AlivePath: 200 {"status":"ok"}로 응답한다. Envoy가 주기적으로 검사한다
//
// 수락은 액세스 토큰과 ID 토큰의 클레임(Claims)을 subject identity로 만든다(Kratos 관리 API). subject identity가 없거나
// state가 active가 아니면 수락 대신 access_denied로 거부하고 거부와 같이 응답한다(GET은 303, POST는 200 {"redirect_to"}).
// Hydra가 2xx가 아닌 상태로 답한 인가 요청은 그 상태의 invalid_consent_challenge로, 로그아웃 요청은 그 상태의
// invalid_logout_challenge로, Hydra가 5xx로 답하거나 Hydra·Kratos에 닿지 않거나 RequestTimeout 안에 끝나지 않으면 502로
// 응답한다.
package consent

import (
	"context"
	"net/http"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/accessrecord"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/approvals"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/refreshhook"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/reply"
)

// handler는 s의 판정을 HTTP 요청과 응답으로 잇는다.
type handler struct {
	service *Service
}

// Handler는 인가 경로, 로그아웃 경로(layout.LogoutPath), 리프레시 토큰 훅 경로(layout.RefreshHookPath), 상태 확인
// 경로(layout.AlivePath)를 처리하는 핸들러다.
func (s *Service) Handler() http.Handler {
	h := &handler{service: s}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+layout.ConsentPath,
		answer("consent_challenge", apierror.InvalidConsentChallenge, s.Start, seeOther))
	mux.HandleFunc("POST "+layout.ConsentPath, h.decide)
	mux.HandleFunc("GET "+layout.ConsentPath+"/request",
		answer("consent_challenge", apierror.InvalidConsentChallenge, s.Describe, reply.Value))
	approved := approvals.Service{
		Sessions: s.Sessions, Store: s.Approved, Settings: s.ClientIDs, Timeout: RequestTimeout, Records: s.Records,
	}
	mux.HandleFunc("GET "+layout.ApprovalsPath, approved.List)
	mux.HandleFunc("DELETE "+layout.ApprovalsPath, approved.Withdraw)
	mux.HandleFunc("GET "+layout.LogoutPath,
		answer("logout_challenge", apierror.InvalidLogoutChallenge, s.Logout, seeOther))
	mux.HandleFunc("GET "+layout.LogoutPath+"/request",
		answer("logout_challenge", apierror.InvalidLogoutChallenge, s.DescribeLogout, reply.Value))
	mux.HandleFunc("POST "+layout.LogoutPath, h.decideLogout)
	mux.HandleFunc("POST "+layout.RefreshHookPath, refreshhook.Handler(s.Refresh))
	mux.HandleFunc("GET "+layout.AlivePath, func(w http.ResponseWriter, _ *http.Request) {
		reply.JSON(w, http.StatusOK, `{"status":"ok"}`)
	})
	return mux
}

// answer는 GET 요청의 쿼리 문자열 param의 challenge와 요청의 세션(session)으로 read가 읽은 값을 write로 응답한다. challenge가 없거나 빈
// 값이면 read를 부르지 않고 400 missing으로 응답한다.
func answer[T any](
	param string, missing func(int) apierror.Error,
	read func(ctx context.Context, session Session, challenge string) (T, error),
	write func(w http.ResponseWriter, r *http.Request, value T),
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), RequestTimeout)
		defer cancel()
		challenge := r.URL.Query().Get(param)
		if challenge == "" {
			reply.Refusal(w, missing(http.StatusBadRequest).Response())
			return
		}
		value, err := read(ctx, session(r), challenge)
		if err != nil {
			reply.Error(w, err)
			return
		}
		write(w, r, value)
	}
}

// seeOther는 address로 303 응답한다.
func seeOther(w http.ResponseWriter, r *http.Request, address string) {
	http.Redirect(w, r, address, http.StatusSeeOther)
}

// decide는 POST ConsentPath다.
func (h *handler) decide(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), RequestTimeout)
	defer cancel()
	var body decideRequest
	if !reply.ReadJSON(w, r, &body) || body.Challenge == "" || body.Accept == nil {
		reply.Refusal(w, apierror.InvalidRequestBody.Response())
		return
	}
	redirect, err := h.service.Decide(ctx, session(r), body.Challenge, *body.Accept, body.Choice)
	if err != nil {
		reply.Error(w, err)
		return
	}
	reply.Value(w, r, redirectResponse{RedirectTo: redirect})
}

// decideLogout은 POST LogoutPath다. 거부하면 본문 없이 204로 응답한다.
func (h *handler) decideLogout(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), RequestTimeout)
	defer cancel()
	var body decideLogoutRequest
	if !reply.ReadJSON(w, r, &body) || body.Challenge == "" || body.Accept == nil {
		reply.Refusal(w, apierror.InvalidRequestBody.Response())
		return
	}
	redirect, err := h.service.DecideLogout(ctx, session(r), body.Challenge, *body.Accept)
	switch {
	case err != nil:
		reply.Error(w, err)
	case *body.Accept:
		reply.Value(w, r, redirectResponse{RedirectTo: redirect})
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// session은 r의 X-Session-Token, Cookie, accessrecord.AddressHeader 헤더 값이다.
func session(r *http.Request) Session {
	return Session{
		Token: r.Header.Get("X-Session-Token"), Cookie: r.Header.Get("Cookie"),
		Address: r.Header.Get(accessrecord.AddressHeader),
	}
}
