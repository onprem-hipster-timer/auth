// Package reply는 인가 서비스(internal/consent)의 JSON 요청 본문을 읽고 JSON 응답과 오류 응답을 쓴다.
package reply

import (
	"encoding/json/v2"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
)

// maxBodyBytes는 ReadJSON이 읽는 본문의 상한이다.
const maxBodyBytes = 1 << 16

// ReadJSON은 r의 본문이 maxBodyBytes까지의 JSON(application/json)이면 body에 읽는다. 읽지 못하면 false다.
func ReadJSON(w http.ResponseWriter, r *http.Request, body any) bool {
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	return media == "application/json" && err == nil && json.Unmarshal(data, body) == nil
}

// Value는 200과 JSON으로 적은 value로 응답한다. JSON으로 적을 수 없으면 Error로 응답한다.
func Value[T any](w http.ResponseWriter, _ *http.Request, value T) {
	out, err := json.Marshal(value, json.Deterministic(true))
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, string(out))
}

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
