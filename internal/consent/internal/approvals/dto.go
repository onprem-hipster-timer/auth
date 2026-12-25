package approvals

import "time"

// Approval은 사용자가 승인한 클라이언트 하나다. ClientName은 client_id가 https 주소인 클라이언트이면 이름을 보여 주는
// 클라이언트(Metadata.Trusted)에만 있다.
type Approval struct {
	ClientID   string `json:"client_id"`
	ClientName string `json:"client_name"`
	// GrantedScope는 준 scope를 표준 이름으로 바꾼 값(hydranames.StandardScopes)이라 offline은 offline_access로 적는다
	GrantedScope []string  `json:"granted_scope"`
	HandledAt    time.Time `json:"handled_at"`
	// Metadata는 client_id가 https 주소인 클라이언트(Client ID Metadata Document)일 때만 있다
	Metadata *Metadata `json:"client_id_metadata,omitzero"`
}

// Metadata는 client_id가 https 주소인 클라이언트의 승인에서 승인 목록이 보여 줄 값이다.
type Metadata struct {
	// Trusted, ClientIDHost, DeclaredName은 마지막 승인의 인가 요청에서 인가 화면이 받은 값(urlclient.Description)과 같다
	Trusted      bool   `json:"trusted"`
	ClientIDHost string `json:"client_id_host"`
	DeclaredName string `json:"declared_name"`
	// ReadGranted, WriteGranted는 읽기, 쓰기 scope를 주었는지다
	ReadGranted  bool `json:"read_granted"`
	WriteGranted bool `json:"write_granted"`
	// OptInGranted는 준 선택 scope(CLIENT_ID_METADATA_OPT_IN_SCOPES)다. 없으면 필드가 없다
	OptInGranted []string `json:"opt_in_granted,omitempty"`
}

// listResponse는 목록 응답의 본문이다.
type listResponse struct {
	Approvals []Approval `json:"approvals"`
}

// withdrawRequest는 철회 요청의 본문이다.
type withdrawRequest struct {
	ClientID string `json:"client_id"`
}
