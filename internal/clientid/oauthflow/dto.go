package oauthflow

// Authorization은 인가 요청 하나를 Hydra로 넘길 때 바꿀 것이다. 빈 값이면 바꾸지 않는다.
type Authorization struct {
	// Path가 비어 있지 않으면 Hydra로 보내는 :path다
	Path string
	// HydraRedirectURI가 비어 있지 않으면 Hydra가 이 redirect URI로 보내는 인가 응답의 주소를 RedirectURI로 시작하게
	// 되돌린다(Location)
	HydraRedirectURI, RedirectURI string
}
