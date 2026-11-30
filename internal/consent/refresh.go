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
)

// RefreshTimeout은 리프레시 토큰 훅 요청 하나를 처리하며 Kratos를 호출하는 시간의 상한이다. Hydra는 훅이 5xx로 답하거나 연결할
// 수 없으면 1초, 2초를 기다려 두 번 더 요청하고, 토큰 요청 하나를 10초 안에 끝내지 못하면 응답 없이 연결을 닫는다. 세 번의 요청과
// 기다리는 시간(최대 9초)이 그 안에 끝나도록 짧게 둔다.
const RefreshTimeout = 2 * time.Second

// refresh는 POST layout.RefreshHookPath다.
func (s *Service) refresh(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), RefreshTimeout)
	defer cancel()
	var body struct {
		Subject string `json:"subject"`
	}
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if media != "application/json" || err != nil || json.Unmarshal(data, &body) != nil || body.Subject == "" {
		writeJSON(w, http.StatusBadRequest, invalidBodyJSON)
		return
	}
	identity, err := s.identity(ctx, body.Subject)
	var status statusError
	switch {
	case errors.As(err, &status) && status == http.StatusNotFound:
		writeJSON(w, http.StatusForbidden, identityNotFoundJSON)
		return
	case err != nil:
		log.Printf("토큰 갱신의 identity를 읽을 수 없음: %v", err)
		writeJSON(w, http.StatusBadGateway, unavailableJSON)
		return
	case identity.State != "active":
		// Kratos는 active가 아닌 identity의 로그인을 거부하고 그 세션을 인정하지 않는다
		writeJSON(w, http.StatusForbidden, identityInactiveJSON)
		return
	}
	claims := Claims(identity)
	out, err := json.Marshal(map[string]any{"session": map[string]any{"access_token": claims, "id_token": claims}},
		json.Deterministic(true))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, string(out))
}
