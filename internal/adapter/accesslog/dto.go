package accesslog

// accessRecord는 계정 접근 기록 한 줄이다. 이메일 등 다른 값은 넣지 않는다.
type accessRecord struct {
	Audit      string  `json:"audit"`
	Event      string  `json:"event"`
	IdentityID string  `json:"identity_id"`
	IP         *string `json:"ip"`
	At         string  `json:"at"`
}
