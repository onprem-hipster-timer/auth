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
	// RequestedScope는 요청한 scope를 표준 이름으로 바꾼 값(hydranames.StandardScopes)이라 offline은 offline_access로 적는다
	RequestedScope []string `json:"requested_scope"`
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

// Upstreams는 Service가 호출하는 주소다.
type Upstreams struct {
	HydraAdmin, KratosAdmin, KratosPublic string
}
