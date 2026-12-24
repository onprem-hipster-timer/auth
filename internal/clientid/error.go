package clientid

// Reason은 문서를 가져오거나 읽지 못한 까닭이다. 밖으로 보여도 되는 고정 문구이고 바탕 오류의 내용을 담지 않는다.
type Reason string

// 문서를 가져오지 못한 까닭. 주소 거절, 이름 풀이 실패, 연결 실패, TLS 실패, 시간 초과는 모두 ReasonUnreachable이다.
const (
	ReasonInvalidURL  Reason = "client_id가 문서 주소로 쓸 수 없는 모양임"
	ReasonUnreachable Reason = "문서 주소에 연결할 수 없음"
	ReasonStatus      Reason = "문서 응답의 상태가 200이 아님"
	ReasonContentType Reason = "문서 응답의 Content-Type이 JSON이 아님"
	ReasonTooLarge    Reason = "문서가 너무 큼"
	ReasonNotObject   Reason = "문서가 JSON 객체가 아님"
	// ReasonKeysHost는 CheckKeysHost가 돌려준다.
	ReasonKeysHost Reason = "jwks_uri의 호스트를 받는 주소로 풀 수 없음"
	// ReasonClientIDMismatch와 ReasonInvalidDocument는 Parse가 돌려준다.
	ReasonClientIDMismatch Reason = "문서의 client_id가 문서 주소와 다름"
	ReasonInvalidDocument  Reason = "문서에 받지 않는 값이 있음"
)

// Error는 문서를 가져오거나 읽지 못한 오류다. Error()는 Reason만 돌려주고, 기록에 남길 바탕 오류는 Unwrap으로 꺼낸다.
// Transient는 다시 시도하면 가져올 수도 있는 실패(연결 실패, 시간 초과, 5xx 응답)인지다.
type Error struct {
	Reason    Reason
	Transient bool
	err       error
}

func (e *Error) Error() string { return string(e.Reason) }

// Unwrap은 바탕 오류다.
func (e *Error) Unwrap() error { return e.err }

func fail(reason Reason, transient bool, err error) *Error {
	return &Error{Reason: reason, Transient: transient, err: err}
}
