package approvals

import (
	"context"
	"encoding/json/v2"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/accessrecord"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/reply"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
	"github.com/onprem-hipster-timer/auth/internal/ory/kratosapi"
)

// maxBodyBytes는 DELETE 본문의 상한이다.
const maxBodyBytes = 1 << 12

// Store는 Hydra 관리 API의 인가 세션(사용자가 수락한 인가)을 읽고 철회한다(internal/consent/internal/hydra).
type Store interface {
	ConsentSessions(ctx context.Context, subject string) ([]hydraapi.OAuth2ConsentSession, error)
	RevokeConsentSessions(ctx context.Context, subject, client string) error
}

// SessionFinder는 X-Session-Token token과 Cookie 헤더 cookie로 찾은 Kratos 세션이다. 세션이 없거나 쓸 수 없는 세션(2단계 인증을
// 마치지 않은 세션 포함)이면 nil이다.
type SessionFinder interface {
	Session(ctx context.Context, token, cookie string) (*kratosapi.Session, error)
}

// Service는 요청의 Kratos 세션의 사용자가 승인한 클라이언트를 보여 주고 철회한다.
type Service struct {
	Sessions SessionFinder
	Store    Store
	Settings clientconfig.Settings
	// Timeout은 요청 하나를 처리하며 Hydra, Kratos를 호출하는 시간 전부의 상한이다
	Timeout time.Duration
	// Records는 철회마다 계정 접근 기록 줄을 쓰는 출력이다(accessrecord.Revoked). nil이면 쓰지 않는다
	Records io.Writer
}

// List는 GET 요청이다. 200 {"approvals": [...]}로 답한다(List). 쓸 수 있는 세션이 없으면 403 consent_forbidden이다.
func (s Service) List(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), s.Timeout)
	defer cancel()
	subject, err := s.subject(ctx, r)
	if err != nil {
		reply.Error(w, err)
		return
	}
	sessions, err := s.Store.ConsentSessions(ctx, subject)
	if err != nil {
		reply.Error(w, err)
		return
	}
	list, err := List(sessions, s.Settings)
	if err != nil {
		reply.Error(w, err)
		return
	}
	out, err := json.Marshal(listResponse{Approvals: list}, json.Deterministic(true))
	if err != nil {
		reply.Error(w, err)
		return
	}
	reply.JSON(w, http.StatusOK, string(out))
}

// Withdraw는 DELETE 요청이다. 본문(JSON {"client_id"})의 클라이언트에 준 승인을 모두 철회하고 204로 답한다. Hydra는 그 승인으로
// 발급한 액세스 토큰과 리프레시 토큰도 철회한다. 승인이 없어도 204다. Hydra가 철회하면 Records에 계정 접근 기록을 쓴다. 본문이 JSON이 아니거나 client_id가 없으면 400
// invalid_request_body, 쓸 수 있는 세션이 없으면 403 consent_forbidden이다.
func (s Service) Withdraw(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), s.Timeout)
	defer cancel()
	var body withdrawRequest
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if media != "application/json" || err != nil || json.Unmarshal(data, &body) != nil || body.ClientID == "" {
		reply.Refusal(w, apierror.InvalidRequestBody.Response())
		return
	}
	subject, err := s.subject(ctx, r)
	if err == nil {
		err = s.Store.RevokeConsentSessions(ctx, subject, body.ClientID)
	}
	if err != nil {
		reply.Error(w, err)
		return
	}
	accessrecord.Revoked(s.Records, subject, r.Header.Get(accessrecord.AddressHeader), body.ClientID)
	w.WriteHeader(http.StatusNoContent)
}

// subject는 r의 X-Session-Token이나 Cookie로 찾은 Kratos 세션의 identity id다. 세션이 없거나 쓸 수 없으면
// apierror.ConsentForbidden이다.
func (s Service) subject(ctx context.Context, r *http.Request) (string, error) {
	token, cookie := r.Header.Get("X-Session-Token"), r.Header.Get("Cookie")
	if token == "" && cookie == "" {
		return "", apierror.ConsentForbidden
	}
	found, err := s.Sessions.Session(ctx, token, cookie)
	switch {
	case err != nil:
		return "", err
	case found == nil || found.Identity == nil || found.Identity.Id == "":
		return "", apierror.ConsentForbidden
	}
	return found.Identity.Id, nil
}
