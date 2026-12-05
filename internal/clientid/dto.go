package clientid

import "time"

// Document는 가져온 문서다. Body는 응답 본문 그대로이고, MaxAge는 응답 Cache-Control의 max-age다
// (no-store, no-cache가 있거나 max-age가 없으면 0).
type Document struct {
	Body   []byte
	MaxAge time.Duration
}
