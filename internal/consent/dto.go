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

// refreshRequest는 POST layout.RefreshHookPath 본문 중 읽는 값이다. SID는 갱신 전 ID 토큰의 추가 클레임
// (session.id_token.id_token_claims.ext) 중 sid 값이고, 형식은 idTokenClaims가 확인한다.
type refreshRequest struct {
	Subject string `json:"subject"`
	Session struct {
		IDToken struct {
			Claims struct {
				Extra struct {
					SID any `json:"sid"`
				} `json:"ext"`
			} `json:"id_token_claims"`
		} `json:"id_token"`
	} `json:"session"`
}

// refreshResponse는 POST layout.RefreshHookPath의 응답 본문이다. Hydra는 이 값으로 액세스 토큰과 ID 토큰의 추가 클레임을
// 바꾼다.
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
