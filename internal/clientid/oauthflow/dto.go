package oauthflow

import "time"

// fallback은 문서를 쓰지 못한 클라이언트의 토큰 요청에 다시 쓰는 것이다.
type fallback struct {
	// uris는 Hydra에 등록된 redirect URI다
	uris []string
	// readAt은 문서를 마지막으로 읽은 시각, until은 등록된 값을 쓸 수 있는 마지막 시각이다. 이 패키지가 만든 클라이언트가 아니면 비어 있다
	readAt, until time.Time
	// err가 있으면 토큰 요청을 Hydra로 넘기지 않는다
	err error
}
