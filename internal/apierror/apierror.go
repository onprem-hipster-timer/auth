// Package apierror는 policy 서비스와 승인 서비스가 클라이언트에 답하는 오류 응답의 형식과 목록(catalog.go)이다. 본문은 형식의
// 값을 JSON으로 인코딩해 만들므로 본문의 상태 코드와 응답의 상태가 늘 같다.
//
// 형식은 두 가지다.
//
//   - Error: Kratos 오류와 같은 {"error":{"id","code","status","reason"}}
//   - Detail, RetryDetail: {"detail"}, 요청 한도는 {"detail","retry_after"}
package apierror

import (
	"encoding/json/v2"
	"net/http"
	"strings"
)

// Response는 오류 응답의 HTTP 상태와 JSON 본문이다.
type Response struct {
	Status int
	Body   string
}

// Error는 Kratos 오류 형식의 오류다. 본문의 code는 Status, status는 Status의 HTTP 상태 문구다.
type Error struct {
	ID     string
	Status int
	Reason string
}

// Response는 e의 상태와 본문이다.
func (e Error) Response() Response {
	type body struct {
		ID     string `json:"id"`
		Code   int    `json:"code"`
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	return Response{e.Status, marshal(struct {
		Error body `json:"error"`
	}{body{e.ID, e.Status, http.StatusText(e.Status), e.Reason}})}
}

// Detail은 {"detail"} 형식의 오류다.
type Detail struct {
	Status int
	Text   string
}

// Response는 d의 상태와 본문이다.
func (d Detail) Response() Response {
	return Response{d.Status, marshal(struct {
		Detail string `json:"detail"`
	}{d.Text})}
}

// RetryDetail은 다시 요청할 수 있을 때까지 남은 초(retry_after)를 함께 적는 {"detail","retry_after"} 형식의 오류다.
type RetryDetail struct {
	Status int
	Text   string
}

// Response는 retry_after가 retryAfter인 d의 상태와 본문이다.
func (d RetryDetail) Response(retryAfter int) Response {
	return Response{d.Status, marshal(struct {
		Detail     string `json:"detail"`
		RetryAfter int    `json:"retry_after"`
	}{d.Text, retryAfter})}
}

// Template은 d의 상태와, retry_after 값 자리에 %d를 둔 본문이다. 문서의 응답 표가 쓴다.
func (d RetryDetail) Template() Response {
	resp := d.Response(0)
	resp.Body = strings.TrimSuffix(resp.Body, "0}") + "%d}"
	return resp
}

// marshal은 v의 JSON이다. 오류 형식의 값은 문자열과 정수뿐이라 인코딩이 실패하지 않는다.
func marshal(v any) string {
	out, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(out)
}
