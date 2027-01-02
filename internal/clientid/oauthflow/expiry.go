package oauthflow

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/hydraclient"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
)

// pendingKey는 지우지 못한 클라이언트에 적는 metadata 키다. policy 서비스를 다시 시작하거나 문서가 돌아와도 지우는 일을 먼저 마친다.
const pendingKey = "document_revocation_pending"

// errEnded는 문서를 확인할 수 없어 Hydra 클라이언트를 지웠다는 뜻이다.
var errEnded = errors.New("문서를 확인할 수 없는 클라이언트를 Hydra에서 지움")

// registration은 이 서비스가 Hydra에 만든 id의 클라이언트다. 없거나 owner가 다르면 nil이다.
func (s *Service) registration(ctx context.Context, id string) (*hydraapi.OAuth2Client, error) {
	got, err := s.hydra.Get(ctx, id)
	if errors.Is(err, hydraclient.ErrNotFound) || err == nil && value(got.Owner) != Owner {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &got, nil
}

// unavailable은 cause로 문서를 쓰지 못한 id의 등록된 클라이언트 got을 계속 쓸 수 있는지 확인한다. 마지막으로 문서를 읽은 때부터 일시적인
// 실패는 MaxStaleAge, 그 밖의 실패는 FailureGrace까지 쓸 수 있고, client_id가 다른 문서면 바로 쓸 수 없다. 쓸 수 있으면 등록된 값을
// FailureAge 동안 기억하고 nil을, 쓸 수 없으면 클라이언트를 지우고 errEnded를 돌려준다. 등록이 없으면 nil이다.
func (s *Service) unavailable(ctx context.Context, id string, got *hydraapi.OAuth2Client, cause error) error {
	if got == nil || lastRead(*got).IsZero() {
		var err error
		if got, err = s.registration(ctx, id); got == nil {
			return err
		}
	}
	var doc *clientid.Error
	_ = errors.As(cause, &doc)
	at := lastRead(*got)
	if pending(*got) || doc != nil && doc.Reason == clientid.ReasonClientIDMismatch {
		return s.end(ctx, id, at)
	}
	if at.IsZero() {
		// 읽은 시각이 없는 클라이언트는 문서를 처음 받지 못한 때부터 센다
		at = s.now()
		metadata := metadataOf(*got)
		metadata[lastReadKey] = at.UTC().Format(time.RFC3339Nano)
		if err := s.hydra.UpdateMetadata(ctx, id, metadata); err != nil {
			return err
		}
	}
	age := s.settings.FailureGrace
	if doc != nil && doc.Transient {
		age = s.settings.MaxStaleAge
	}
	f := fallback{uris: value(got.RedirectUris), readAt: at, until: at.Add(age)}
	if s.now().After(f.until) {
		return s.end(ctx, id, at)
	}
	s.failed.Put(id, f, FailureAge)
	return nil
}

// pending은 got이 지우지 못한 클라이언트인지다.
func pending(got hydraapi.OAuth2Client) bool {
	m, _ := value(got.Metadata).(map[string]any)
	return m[pendingKey] == true
}

// end는 문서를 마지막으로 읽은 시각이 at인 id의 클라이언트를 지우고 errEnded를 돌려준다. 지우기 직전에 owner와 시각을 다시 읽어 다른
// policy 서비스가 문서를 새로 읽었으면 지우지 않는다. 지우지 못하면 pendingKey를 적고 그 오류를 돌려준다.
func (s *Service) end(ctx context.Context, id string, at time.Time) error {
	s.failed.Put(id, fallback{}, 0)
	got, err := s.registration(ctx, id)
	if err != nil {
		return err
	}
	if got == nil {
		return errEnded
	}
	if lastRead(*got).After(at) {
		return errors.New("다른 policy 서비스가 문서를 새로 읽어 클라이언트를 지우지 않음")
	}
	err = s.hydra.Delete(ctx, id)
	if err == nil || errors.Is(err, hydraclient.ErrNotFound) {
		// 기억한 문서를 버려 다음 인가 요청이 클라이언트를 다시 만들게 한다
		s.clients.Put(id, clientid.Client{}, 0)
		return errEnded
	}
	if pending(*got) {
		return err
	}
	// 삭제 응답을 기다리는 동안 다른 서비스가 바꾼 등록에 삭제 표시를 남기지 않는다
	current, lookupErr := s.registration(ctx, id)
	if current == nil || !lastRead(*current).Equal(lastRead(*got)) {
		return errors.Join(err, lookupErr)
	}
	metadata := metadataOf(*current)
	metadata[pendingKey] = true
	return errors.Join(err, s.hydra.UpdateMetadata(ctx, id, metadata))
}

// tokenError는 토큰 요청에 답할 Error다. 클라이언트를 지웠으면 다시 시도할 수 없고, Hydra 관리 API의 실패는 다시 시도할 수 있다.
func tokenError(id string, err error) error {
	return &Error{Transient: !errors.Is(err, errEnded), err: fmt.Errorf("client_id %q: %w", id, err)}
}
