package consent

import (
	"context"
	"encoding/json/v2"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/reply"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/urlclient"
)

// RefreshTimeout은 리프레시 토큰 훅 요청 하나를 처리하며 Kratos를 호출하는 시간의 상한이다. Hydra는 훅이 5xx로 답하거나 연결할
// 수 없으면 1초, 2초를 기다려 두 번 더 요청하고, 토큰 요청 하나를 10초 안에 끝내지 못하면 응답 없이 연결을 닫는다. 세 번의 요청과
// 기다리는 시간(최대 9초)이 그 안에 끝나도록 짧게 둔다.
const RefreshTimeout = 2 * time.Second

// refresh는 POST layout.RefreshHookPath다.
func (h *handler) refresh(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), RefreshTimeout)
	defer cancel()
	var body refreshRequest
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if media != "application/json" || err != nil || json.Unmarshal(data, &body) != nil || body.Subject == "" {
		reply.Refusal(w, apierror.InvalidRequestBody.Response())
		return
	}
	claims, err := h.service.Refresh(ctx, body.Subject)
	if err != nil {
		reply.Error(w, err)
		return
	}
	claims = urlclient.RefreshedClaims(body.Session.Extra, claims)
	var out refreshResponse
	out.Session.AccessToken, out.Session.IDToken = claims, idTokenClaims(claims, body.Session.IDToken.Claims.Extra.SID)
	resp, err := json.Marshal(out, json.Deterministic(true))
	if err != nil {
		reply.Error(w, err)
		return
	}
	reply.JSON(w, http.StatusOK, string(resp))
}
