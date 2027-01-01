package oauthflow

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/hydraclient"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/urlshape"
	"github.com/onprem-hipster-timer/auth/internal/clientid/tempchatgptappauth"
)

// tokenSyncTimeout은 토큰 요청 하나가 문서를 다시 읽고 Hydra 클라이언트를 맞추기를 기다리는 시간이다.
const tokenSyncTimeout = 10 * time.Second

// client는 id의 문서를 읽은 클라이언트다. 기억한 문서가 없으면 가져와 맞춘다(load). 같은 id를 동시에 다루면 한 번만 한다. ctx가 끝나면
// 기다리기를 그만두고 Transient인 *Error다. 함께 기다리는 다른 호출의 작업은 이어진다.
func (s *Service) client(ctx context.Context, id string) (clientid.Client, error) {
	if c, ok := s.clients.Get(id); ok {
		return c, nil
	}
	result := s.group.DoChan(id, func() (any, error) { return s.load(context.WithoutCancel(ctx), id) })
	select {
	case r := <-result:
		if r.Err != nil {
			return clientid.Client{}, r.Err
		}
		return r.Val.(clientid.Client), nil
	case <-ctx.Done():
		return clientid.Client{}, documentError(id, &Error{Transient: true, err: ctx.Err()})
	}
}

// load는 id의 문서를 가져와 읽고(read), 등록 가능 도메인을 물은 결과(newDomain)와 함께 Hydra 클라이언트를 맞춘 뒤 기억한다. 실패하면
// 실패한 것을 FailureAge 동안 기억한다.
func (s *Service) load(ctx context.Context, id string) (clientid.Client, error) {
	c, maxAge, err := s.read(ctx, id)
	if err == nil {
		if err = s.sync(ctx, c, s.now(), s.newDomain(ctx, id)); err == nil {
			s.clients.Put(id, c, cacheAge(maxAge))
			return c, nil
		}
	}
	if _, failed := s.failed.Get(id); !failed {
		s.failed.Put(id, nil, FailureAge)
	}
	return clientid.Client{}, documentError(id, err)
}

// read는 id의 문서를 가져와 읽은 클라이언트와 문서의 max-age다. ChatGPT 앱별 문서의 인증 방식은 tempchatgptappauth.Auth가 정한다.
func (s *Service) read(ctx context.Context, id string) (clientid.Client, time.Duration, error) {
	doc, err := s.fetcher.Fetch(ctx, id)
	if err != nil {
		return clientid.Client{}, 0, err
	}
	c, err := clientid.Parse(id, doc.Body)
	if err == nil {
		c.Auth = tempchatgptappauth.Auth(id, doc.Body, c.Auth)
	}
	return c, doc.MaxAge, err
}

// cacheAge는 max-age가 maxAge인 문서를 다시 쓰는 시간이다. MinCacheAge에서 MaxCacheAge 사이로 맞춘다.
func cacheAge(maxAge time.Duration) time.Duration {
	return min(max(maxAge, MinCacheAge), MaxCacheAge)
}

// refresh는 id(isURL)가 이 패키지가 Hydra에 만든 클라이언트이면 문서로 맞추기를(refreshOwned) tokenSyncTimeout까지 기다린다. 인가 요청
// 없이 리프레시 토큰만 쓰는 클라이언트의 jwks_uri, 서명 알고리즘도 이때 바뀐다. 맞추지 못하면 까닭을 기록하고 Hydra 클라이언트를 그대로
// 둔다. 같은 id의 토큰 요청이 동시에 오면 한 번만 한다. 기다리기를 그만둬도 작업은 이어진다.
func (s *Service) refresh(ctx context.Context, id string) {
	// 문서 주소의 모양이 아닌 id로는 이 패키지가 클라이언트를 만들지 않는다
	if urlshape.Check(id) != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, tokenSyncTimeout)
	defer cancel()
	result := s.refreshes.DoChan(id, func() (any, error) { return nil, s.refreshOwned(context.WithoutCancel(ctx), id) })
	var err error
	select {
	case r := <-result:
		err = r.Err
	case <-ctx.Done():
		err = documentError(id, &Error{Transient: true, err: ctx.Err()})
	}
	if err != nil {
		log.Printf("토큰 요청에서 문서로 맞추지 못한 클라이언트: %v", err)
	}
}

// refreshOwned는 기억한 문서가 없는 id의 Hydra 클라이언트가 이 패키지가 만든 것이면 문서를 다시 읽어 맞춘다(client). 맞추지 못했거나,
// Hydra에 없거나, owner가 다르거나, Hydra에서 읽지 못한 id는 FailureAge 동안 Hydra에 다시 묻지 않는다.
func (s *Service) refreshOwned(ctx context.Context, id string) error {
	if _, ok := s.clients.Get(id); ok {
		return nil
	}
	uris, failed := s.failed.Get(id)
	if failed && uris != nil {
		return nil
	}
	registered, owned := s.owned(ctx, id)
	// 인가 요청에서 이미 문서를 받지 못했으면 등록된 주소만 기억한다
	if !owned || failed {
		s.failed.Put(id, registered, FailureAge)
		return nil
	}
	_, err := s.client(ctx, id)
	if err != nil {
		s.failed.Put(id, registered, FailureAge)
	}
	return err
}

// owned는 Hydra에 id의 클라이언트가 있고 owner가 Owner이면 그 redirect URI와 true를 돌려준다. 확인하지 못하면 빈 목록과 false다.
func (s *Service) owned(ctx context.Context, id string) ([]string, bool) {
	got, err := s.hydra.Get(ctx, id)
	if err != nil || value(got.Owner) != Owner {
		return []string{}, false
	}
	return append([]string{}, value(got.RedirectUris)...), true
}

// sync는 문서를 새로 읽은 시각과 등록할 값을 Hydra에 적는다. 다른 서비스가 더 나중에 읽은 값은 그대로 둔다.
func (s *Service) sync(ctx context.Context, c clientid.Client, at time.Time, newDomain string) error {
	got, err := s.hydra.Get(ctx, c.ID)
	if err != nil && !errors.Is(err, hydraclient.ErrNotFound) {
		return hydraError(err)
	}
	if err == nil {
		if value(got.Owner) != Owner {
			return refuse(errors.New("같은 id의 클라이언트가 Hydra에 있고 owner가 다름"))
		}
		if lastRead(got).After(at) {
			return nil
		}
	}
	metadata := metadataOf(got)
	metadata[MetadataNewDomain] = newDomain
	metadata[lastReadKey] = at.UTC().Format(time.RFC3339Nano)
	want := hydraClient(c, s.settings, metadata)
	switch {
	case errors.Is(err, hydraclient.ErrNotFound):
		err = s.hydra.Create(ctx, want)
	case fingerprint(got) != fingerprint(want):
		err = s.hydra.Update(ctx, c.ID, want)
	default:
		err = s.hydra.UpdateMetadata(ctx, c.ID, metadata)
	}
	if err != nil {
		return hydraError(err)
	}
	return nil
}

// documentError는 id의 문서를 가져오거나 읽거나 Hydra 클라이언트를 맞추지 못한 오류 err의 Error다.
func documentError(id string, err error) error {
	var e *Error
	if errors.As(err, &e) {
		return &Error{Transient: e.Transient, err: fmt.Errorf("client_id %q: %w", id, e.err)}
	}
	var docErr *clientid.Error
	if errors.As(err, &docErr) {
		return &Error{Transient: docErr.Transient, err: fmt.Errorf("client_id %q: %w: %w", id, err, errors.Unwrap(docErr))}
	}
	return &Error{err: fmt.Errorf("client_id %q: %w", id, err)}
}

// hydraError는 Hydra 클라이언트를 맞추지 못한 오류다. 5xx가 아닌 응답만 Transient가 아니다. 409(동시에 만든 다른 요청)도
// Transient다.
func hydraError(err error) *Error {
	var status *hydraclient.StatusError
	transient := !errors.As(err, &status) || status.Status >= 500
	return &Error{Transient: transient, err: fmt.Errorf("클라이언트를 Hydra에 맞추지 못함: %w", err)}
}
