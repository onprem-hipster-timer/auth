package accessrecord

// line은 기록 한 줄이다. 필드 순서가 줄의 키 순서다.
type line struct {
	Audit      string   `json:"audit"`
	Event      string   `json:"event"`
	IdentityID string   `json:"identity_id"`
	IP         *string  `json:"ip"`
	At         string   `json:"at"`
	ClientID   string   `json:"client_id"`
	Scope      []string `json:"scope,omitzero"`
}
