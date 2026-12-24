package urlclient

// Client는 client_id가 https 주소인 클라이언트를 사용자에게 알리는 값이다.
type Client struct {
	// Trusted는 클라이언트 이름을 보여 주는지다. client_id가 CLIENT_ID_METADATA_TRUSTED_CLIENTS에 있고 redirect URI가
	// 루프백 주소가 아닐 때만 true다
	Trusted bool `json:"trusted"`
	// ClientIDHost는 client_id 주소의 호스트다
	ClientIDHost string `json:"client_id_host"`
	// DeclaredName은 문서의 client_name이다. 없으면 빈 값이다
	DeclaredName string `json:"declared_name"`
}

// Description은 client_id가 https 주소인 클라이언트의 인가 요청에서 인가 화면이 보여 줄 값이다.
type Description struct {
	Client
	// RedirectHost는 인가 응답을 받을 redirect URI의 호스트다(클라이언트가 보낸 표기)
	RedirectHost string `json:"redirect_host"`
	// LoopbackRedirect는 redirect URI가 루프백 http 주소인지다
	LoopbackRedirect bool `json:"loopback_redirect"`
	// NewDomain은 client_id의 호스트를 최근 등록한 도메인의 이름으로 보는지다(yes, no, unknown)
	NewDomain string `json:"new_domain"`
	// ReadRequested, WriteRequested는 읽기, 쓰기 scope를 요청했는지다
	ReadRequested  bool `json:"read_requested"`
	WriteRequested bool `json:"write_requested"`
	// OptInRequested는 요청한 선택 scope(CLIENT_ID_METADATA_OPT_IN_SCOPES)다. 없으면 필드가 없다
	OptInRequested []string `json:"opt_in_requested,omitempty"`
}

// Choice는 사용자가 인가 화면에서 켠 권한이고 POST ConsentPath 본문의 write, opt_in이다. 둘 다 없으면 켜지 않은 것이다.
type Choice struct {
	// Write는 쓰기 scope를 줄지다
	Write bool `json:"write"`
	// OptIn은 줄 선택 scope(CLIENT_ID_METADATA_OPT_IN_SCOPES)다
	OptIn []string `json:"opt_in"`
}
