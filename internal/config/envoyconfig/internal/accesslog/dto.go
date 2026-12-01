package accesslog

// Field는 접근 로그 JSON의 필드 하나다. Format은 Envoy의 치환 형식이다.
type Field struct {
	Name, Format, Description string
}
