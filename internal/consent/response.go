package consent

import (
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
)

// writeError는 err가 담은 apierror.Error로 응답한다. 담지 않았으면 502(apierror.Unavailable)다.
func writeError(w http.ResponseWriter, err error) {
	var refusal apierror.Error
	if errors.As(err, &refusal) {
		writeRefusal(w, refusal.Response())
		return
	}
	log.Printf("요청을 처리할 수 없음: %v", err)
	writeRefusal(w, apierror.Unavailable.Response())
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
