package consent

import "github.com/onprem-hipster-timer/auth/internal/consent/internal/urlclient"

// Session은 인가 요청을 처리할 세션을 찾는 요청의 X-Session-Token과 Cookie 헤더 값과, 계정 접근 기록에 쓰는 클라이언트
// 주소(accessrecord.AddressHeader, 없으면 빈 값)다.
type Session struct {
	Token, Cookie, Address string
}

// Description은 인가 화면이 보여 줄 인가 요청 값이고 GET ConsentPath/request의 응답 본문이다.
// ClientName은 client_id가 https 주소인 클라이언트이면 이름을 보여 주는 클라이언트(MetadataClient.Trusted)에만 있다.
type Description struct {
	ClientID          string   `json:"client_id"`
	ClientName        string   `json:"client_name"`
	RequestedAudience []string `json:"requested_access_token_audience"`
	RequestedScope    []string `json:"requested_scope"`
	// MetadataClient는 client_id가 https 주소인 클라이언트(Client ID Metadata Document)일 때만 있다
	MetadataClient *MetadataClient `json:"client_id_metadata,omitzero"`
}

// MetadataClient는 client_id가 https 주소인 클라이언트의 인가 요청에서 인가 화면이 보여 줄 값이다(urlclient.Description).
type MetadataClient = urlclient.Description

// Choice는 client_id가 https 주소인 클라이언트의 인가 요청에서 사용자가 인가 화면에서 고른 권한이다(urlclient.Choice).
type Choice = urlclient.Choice

// decideRequest는 POST ConsentPath의 본문이다. Choice는 client_id가 https 주소인 클라이언트에만 쓴다.
type decideRequest struct {
	Challenge string `json:"consent_challenge"`
	Accept    *bool  `json:"accept"`
	Choice
}

// LogoutDescription은 인가 화면이 보여 줄 로그아웃 요청 값이고 GET layout.LogoutPath/request의 응답 본문이다. ClientName은 이름을
// 보여 주는 클라이언트(MetadataClient.Trusted)에만 있다.
type LogoutDescription struct {
	ClientID       string           `json:"client_id"`
	ClientName     string           `json:"client_name"`
	MetadataClient urlclient.Client `json:"client_id_metadata"`
}

// decideLogoutRequest는 POST layout.LogoutPath의 본문이다.
type decideLogoutRequest struct {
	Challenge string `json:"logout_challenge"`
	Accept    *bool  `json:"accept"`
}

// redirectResponse는 POST ConsentPath와 수락한 POST layout.LogoutPath의 응답 본문이다.
type redirectResponse struct {
	RedirectTo string `json:"redirect_to"`
}

// refreshRequest는 POST layout.RefreshHookPath 본문 중 읽는 값이다. SID는 갱신 전 ID 토큰의 추가 클레임
// (session.id_token.id_token_claims.ext) 중 sid 값이고, 형식은 identityclaims.WithSID가 확인한다.
type refreshRequest struct {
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
