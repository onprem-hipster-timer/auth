package ready

// Target은 확인할 대상 하나다. Name은 응답에 적는 이름이다.
type Target struct {
	Name  string
	Check Check
}
