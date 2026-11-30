package apierror

// Response는 오류 응답의 HTTP 상태와 JSON 본문이다.
type Response struct {
	Status int
	Body   string
}
