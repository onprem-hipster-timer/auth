// Package reply는 인가 서비스(internal/consent)의 JSON 응답과 오류 응답을 쓴다.
package reply

import (
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
)

// Error는 err가 담은 apierror.Error로 응답한다. 담지 않았으면 502(apierror.Unavailable)다.
func Error(w http.ResponseWriter, err error) {
	var refusal apierror.Error
	if errors.As(err, &refusal) {
		Refusal(w, refusal.Response())
		return
	}
	log.Printf("요청을 처리할 수 없음: %v", err)
	Refusal(w, apierror.Unavailable.Response())
}

// Refusal은 resp의 상태와 본문으로 응답한다.
func Refusal(w http.ResponseWriter, resp apierror.Response) {
	JSON(w, resp.Status, resp.Body)
}

// JSON은 status와 JSON 본문 body로 응답한다.
func JSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}
