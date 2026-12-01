package consent

// Session은 인가 요청을 처리할 세션을 찾는 요청의 X-Session-Token과 Cookie 헤더 값이다.
type Session struct {
	Token, Cookie string
}

// Description은 인가 화면이 보여 줄 인가 요청 값이고 GET ConsentPath/request의 응답 본문이다.
type Description struct {
	ClientID          string   `json:"client_id"`
	ClientName        string   `json:"client_name"`
	RequestedAudience []string `json:"requested_access_token_audience"`
	RequestedScope    []string `json:"requested_scope"`
}

// decideRequest는 POST ConsentPath의 본문이다.
type decideRequest struct {
	Challenge string `json:"consent_challenge"`
	Accept    *bool  `json:"accept"`
}

// redirectResponse는 POST ConsentPath의 응답 본문이다.
type redirectResponse struct {
	RedirectTo string `json:"redirect_to"`
}

// refreshRequest는 POST layout.RefreshHookPath 본문 중 읽는 값이다.
type refreshRequest struct {
	Subject string `json:"subject"`
}

// refreshResponse는 POST layout.RefreshHookPath의 응답 본문이다. 액세스 토큰과 ID 토큰에 같은 클레임을 담는다.
type refreshResponse struct {
	Session struct {
		AccessToken map[string]any `json:"access_token"`
		IDToken     map[string]any `json:"id_token"`
	} `json:"session"`
}

// Upstreams는 Service가 호출하는 주소다.
type Upstreams struct {
	HydraAdmin, KratosAdmin, KratosPublic string
}
