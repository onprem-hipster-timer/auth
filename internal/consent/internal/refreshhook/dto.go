package refreshhook

// hookRequest는 POST layout.RefreshHookPath 본문 중 읽는 값이다. SID는 갱신 전 ID 토큰의 추가 클레임
// (session.id_token.id_token_claims.ext) 중 sid 값이고, 형식은 identityclaims.WithSID가 확인한다.
type hookRequest struct {
	Subject string `json:"subject"`
	Session struct {
		// Extra는 인가 때 액세스 토큰에 넣은 클레임이다
		Extra   map[string]any `json:"extra"`
		IDToken struct {
			Claims struct {
				Extra struct {
					SID any `json:"sid"`
				} `json:"ext"`
			} `json:"id_token_claims"`
		} `json:"id_token"`
	} `json:"session"`
}

// hookResponse는 POST layout.RefreshHookPath의 응답 본문이다. Hydra는 이 값으로 액세스 토큰과 ID 토큰의 추가 클레임을
// 바꾼다.
type hookResponse struct {
	Session struct {
		AccessToken map[string]any `json:"access_token"`
		IDToken     map[string]any `json:"id_token"`
	} `json:"session"`
}
