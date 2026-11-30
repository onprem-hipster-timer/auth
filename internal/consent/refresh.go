package consent

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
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
		writeRefusal(w, apierror.InvalidRequestBody.Response())
		return
	}
	claims, err := h.service.Refresh(ctx, body.Subject)
	switch {
	case errors.Is(err, ErrIdentityNotFound):
		writeRefusal(w, apierror.IdentityNotFound.Response())
		return
	case errors.Is(err, ErrIdentityInactive):
		writeRefusal(w, apierror.IdentityInactive.Response())
		return
	case err != nil:
		log.Printf("토큰 갱신의 identity를 읽을 수 없음: %v", err)
		writeRefusal(w, apierror.Unavailable.Response())
		return
	}
	var out refreshResponse
	out.Session.AccessToken, out.Session.IDToken = claims, claims
	resp, err := json.Marshal(out, json.Deterministic(true))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, string(resp))
}
