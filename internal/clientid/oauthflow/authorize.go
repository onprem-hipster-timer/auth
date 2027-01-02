package oauthflow

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/tempclaudecoderedirect"
)

// Authorize는 Hydra의 인가 엔드포인트로 가는 요청의 :path를 보고 Hydra로 넘길 때 바꿀 것을 돌려준다. Hydra로 넘기지 않을 요청이면
// *Error다. 바꾸는 것은 문서에 포트 없이 적은 localhost redirect_uri뿐이다(tempclaudecoderedirect.Authorize).
//
// client_id 값 중 https://로 시작하는 것이 없으면 빈 값이다. 있으면 client_id와 redirect_uri가 하나씩이고 redirect_uri가 비어 있지
// 않아야 하며, request, request_uri가 없어야 하고, client_id가 이 서버의 issuer나 resource가 아니어야
// 하며(clientconfig.Settings.IsOwnIdentifier), 문서를 읽어 Hydra 클라이언트를 맞출 수 있어야 한다. private_key_jwt 클라이언트의
// 요청에는 code_challenge가 있어야 한다. redirect_uri가 문서에 있는지와 none 클라이언트의 PKCE, code_challenge_method는 Hydra가
// 확인한다.
func (s *Service) Authorize(ctx context.Context, path string) (a tempclaudecoderedirect.Authorization, err error) {
	_, rawQuery, _ := strings.Cut(path, "?")
	// Hydra가 읽는 것과 같이 읽을 수 없는 항목만 버리고 읽는다
	query, _ := url.ParseQuery(rawQuery)
	ids := query["client_id"]
	if !slices.ContainsFunc(ids, isURL) {
		return a, nil
	}
	// 인가 화면은 인가 요청의 redirect_uri를 보여 준다. Hydra는 빠진 redirect_uri를 등록된 주소로 채운다
	if len(ids) != 1 || len(query["redirect_uri"]) != 1 || query.Get("redirect_uri") == "" {
		return a, refuse(errors.New("client_id, redirect_uri가 하나가 아니거나 redirect_uri가 비어 있음"))
	}
	if query.Has("request") || query.Has("request_uri") {
		return a, refuse(errors.New("client_id가 https 주소인 인가 요청의 request, request_uri"))
	}
	if s.settings.IsOwnIdentifier(ids[0]) {
		return a, refuse(errors.New("client_id " + ids[0] + "가 이 서버의 issuer나 resource와 같음"))
	}
	c, err := s.client(ctx, ids[0], nil)
	if err != nil {
		return a, err
	}
	if c.Auth.Method != clientid.AuthNone && query.Get("code_challenge") == "" {
		return a, refuse(errors.New("client_id " + ids[0] + "의 인가 요청에 code_challenge가 없음"))
	}
	a, err = tempclaudecoderedirect.Authorize(path, c.RedirectURIs)
	if err != nil {
		return a, refuse(err)
	}
	return a, nil
}

// maxFormMemory는 AuthorizeForm이 멀티파트 본문을 메모리에 두는 상한이다. Hydra가 인가 요청 본문을 읽는 상한과 같다.
const maxFormMemory = 1 << 20

// AuthorizeForm은 본문이 있는 인가 요청을 본다. :path path의 쿼리와 Content-Type이 contentType인 본문 body를 Hydra와 같이 합쳐
// 읽고, client_id 값 중 https://로 시작하는 것이 있거나 읽을 수 없으면 *Error다. client_id가 https 주소인 인가 요청은 본문 없이
// 쿼리로만 받는다.
func (s *Service) AuthorizeForm(path, contentType string, body []byte) error {
	req, err := http.NewRequest(http.MethodPost, path, bytes.NewReader(body)) //nolint:noctx // 요청을 보내지 않고 본문만 읽는다
	if err != nil {
		return refuse(err)
	}
	req.Header.Set("Content-Type", contentType)
	if err := req.ParseMultipartForm(maxFormMemory); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		return refuse(err)
	}
	if slices.ContainsFunc(req.Form["client_id"], isURL) {
		return refuse(errors.New("client_id가 https 주소인 인가 요청의 본문"))
	}
	return nil
}
