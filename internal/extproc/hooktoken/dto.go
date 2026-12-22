package hooktoken

// Hydra는 hook-client가 호출하는 Hydra 공개 API와 관리 API의 주소다.
type Hydra struct {
	Public, Admin string
}

// hookClient는 훅 클라이언트 파일(layout.HookClientFile)에서 토큰 요청에 쓰는 값이다.
type hookClient struct {
	ID       string   `json:"client_id"`
	Secret   string   `json:"client_secret"`
	Audience []string `json:"audience"`
}

// tokenResponse는 Hydra 토큰 엔드포인트의 성공 응답에서 읽는 값이다.
type tokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int64  `json:"expires_in"`
}

// oauthError는 Hydra 토큰 엔드포인트의 오류 응답에서 읽는 값이다.
type oauthError struct {
	Code string `json:"error"`
}
