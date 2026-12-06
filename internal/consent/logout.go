package consent

import (
	"context"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
)

// Logout은 challenge의 로그아웃 요청을 처음 받았을 때 브라우저를 보낼 주소다. 클라이언트가 id_token_hint로 시작한
// 요청(rp_initiated)은 수락하고(accept) Hydra가 반환한 redirect_to를 반환한다. 그 밖의 요청은 OpenID Connect RP-Initiated
// Logout 1.0 2절에 따라 사용자의 확인이 필요하므로, 거부하고(reject) apierror.IDTokenHintRequired를 반환한다.
func (s *Service) Logout(ctx context.Context, challenge string) (string, error) {
	req, err := s.Logouts.LogoutRequest(ctx, challenge)
	if err != nil {
		return "", err
	}
	if !value(req.RpInitiated) {
		if err := s.Logouts.RejectLogoutRequest(ctx, challenge); err != nil {
			return "", err
		}
		return "", apierror.IDTokenHintRequired
	}
	return redirect(s.Logouts.AcceptLogoutRequest(ctx, challenge))
}
