package consent

import (
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/consent/internal/hydra"
)

// writeError는 err에 맞는 JSON 오류로 응답한다. err가 담은 apierror.Error는 그대로, errUpstream이 아닌 4xx hydra.StatusError는
// 그 상태의 invalid_consent_challenge, 그 밖에는 502다.
func writeError(w http.ResponseWriter, err error) {
	var refusal apierror.Error
	var status hydra.StatusError
	switch {
	case errors.As(err, &refusal):
		writeRefusal(w, refusal.Response())
	case !errors.Is(err, errUpstream) && errors.As(err, &status) && status < http.StatusInternalServerError:
		writeInvalidChallenge(w, int(status))
	default:
		log.Printf("요청을 처리할 수 없음: %v", err)
		writeRefusal(w, apierror.Unavailable.Response())
	}
}

// writeInvalidChallenge는 status의 invalid_consent_challenge로 응답한다.
func writeInvalidChallenge(w http.ResponseWriter, status int) {
	writeRefusal(w, apierror.InvalidConsentChallenge(status).Response())
}

// writeRefusal은 resp의 상태와 본문으로 응답한다.
func writeRefusal(w http.ResponseWriter, resp apierror.Response) {
	writeJSON(w, resp.Status, resp.Body)
}

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}
