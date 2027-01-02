package oauthflow

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/hydraclient"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/urlshape"
	"github.com/onprem-hipster-timer/auth/internal/clientid/tempchatgptappauth"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
)

// tokenSyncTimeout은 토큰 요청 하나가 문서를 다시 읽고 Hydra 클라이언트를 맞추기를 기다리는 시간이다.
const tokenSyncTimeout = 10 * time.Second

// errRejected는 Hydra가 문서에서 읽은 값으로 클라이언트를 바꾸는 요청을 거절했다는 뜻이다.
var errRejected = errors.New("문서에서 읽은 값을 Hydra가 받지 않음")

// client는 id의 문서를 읽은 클라이언트다. 기억한 문서가 없으면 가져와 맞춘다(load). 같은 id를 동시에 다루면 한 번만 한다. ctx가 끝나면
// 기다리기를 그만두고 Transient인 *Error다. 함께 기다리는 다른 호출의 작업은 이어진다.
func (s *Service) client(ctx context.Context, id string, known *hydraapi.OAuth2Client) (clientid.Client, error) {
	if c, ok := s.clients.Get(id); ok {
		return c, nil
	}
	result := s.group.DoChan(id, func() (any, error) { return s.load(context.WithoutCancel(ctx), id, known) })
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

// load는 id의 문서를 가져와 읽고(read), 등록 가능 도메인을 물은 결과(newDomain)와 함께 Hydra 클라이언트를 맞춘 뒤 기억한다. 문서를 쓰지
// 못하면 등록된 클라이언트를 계속 쓸 수 있는지 확인한다(unavailable). known은 이미 읽은 Hydra 클라이언트이고, 없으면 nil이다.
func (s *Service) load(ctx context.Context, id string, known *hydraapi.OAuth2Client) (clientid.Client, error) {
	c, maxAge, err := s.read(ctx, id)
	if err != nil {
		cause := documentError(id, err)
		if failure := s.unavailable(ctx, id, known, err); failure != nil {
			transient := cause.Transient || !errors.Is(failure, errEnded)
			return clientid.Client{}, &Error{Transient: transient, err: fmt.Errorf("%w: %s", failure, cause.Error())}
		}
		return clientid.Client{}, cause
	}
	if err = s.sync(ctx, c, s.now(), s.newDomain(ctx, id)); err != nil {
		return clientid.Client{}, documentError(id, err)
	}
	s.failed.Put(id, fallback{}, 0)
	s.clients.Put(id, c, cacheAge(maxAge))
	return c, nil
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
// 없이 리프레시 토큰만 쓰는 클라이언트의 jwks_uri, 서명 알고리즘도 이때 바뀐다. 시간이 끝나면 일시적인 실패로 보고 등록된 값을 쓴다. 토큰
// 요청을 Hydra로 넘기지 않아야 하면 *Error다. 같은 id의 토큰 요청이 동시에 오면 한 번만 한다. 기다리기를 그만둬도 작업은 이어진다.
func (s *Service) refresh(ctx context.Context, id string) error {
	// 문서 주소의 모양이 아닌 id로는 이 패키지가 클라이언트를 만들지 않는다
	if urlshape.Check(id) != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, tokenSyncTimeout)
	defer cancel()
	result := s.refreshes.DoChan(id, func() (any, error) { return nil, s.refreshOwned(context.WithoutCancel(ctx), id) })
	select {
	case r := <-result:
		return r.Err
	case <-ctx.Done():
		if f, ok := s.failed.Get(id); ok && !s.now().After(f.until) {
			return nil
		}
		return tokenError(id, ctx.Err())
	}
}

// refreshOwned는 기억한 문서가 없는 id의 Hydra 클라이언트가 이 패키지가 만든 것이면 문서를 다시 읽어 맞춘다(client). 문서를 쓰지 못했거나,
// Hydra에 없거나, owner가 다르거나, Hydra에서 읽지 못한 id는 FailureAge 동안 다시 묻지 않는다. 그동안에도 등록된 값을 쓸 기한이 지나면
// 클라이언트를 지운다(end).
func (s *Service) refreshOwned(ctx context.Context, id string) error {
	if _, ok := s.clients.Get(id); ok {
		return nil
	}
	if f, ok := s.failed.Get(id); ok {
		if !f.until.IsZero() && s.now().After(f.until) {
			return tokenError(id, s.end(ctx, id, f.readAt))
		}
		return f.err
	}
	got, err := s.registration(ctx, id)
	if err != nil {
		err = tokenError(id, err)
	}
	if got == nil {
		s.failed.Put(id, fallback{err: err}, FailureAge)
		return err
	}
	at := lastRead(*got)
	if pending(*got) {
		return tokenError(id, s.end(ctx, id, at))
	}
	if at.IsZero() {
		at = s.now()
	}
	// 문서를 기다리다 시간이 끝난 요청(refresh)이 쓴다
	f := fallback{uris: value(got.RedirectUris), readAt: at, until: at.Add(s.settings.MaxStaleAge)}
	s.failed.Put(id, f, FailureAge)
	_, err = s.client(ctx, id, got)
	var doc *clientid.Error
	switch {
	case err == nil:
		return nil
	case errors.As(err, &doc):
		// 등록된 값을 쓸 기한은 load가 확인했다
	case errors.Is(err, errRejected):
		// Hydra가 클라이언트로 받지 않는 문서도 받지 않는 문서로 다룬다
		if failure := s.unavailable(ctx, id, got, err); failure != nil {
			s.failed.Put(id, fallback{}, 0)
			return tokenError(id, failure)
		}
	default:
		s.failed.Put(id, fallback{}, 0)
		return tokenError(id, err)
	}
	log.Printf("토큰 요청에서 문서로 맞추지 못한 클라이언트: %v", err)
	return nil
}

// sync는 문서를 새로 읽은 시각과 등록할 값을 Hydra에 적는다. 다른 서비스가 더 나중에 읽은 값은 그대로 둔다.
func (s *Service) sync(ctx context.Context, c clientid.Client, at time.Time, newDomain string) error {
	got, err := s.hydra.Get(ctx, c.ID)
	if err != nil && !errors.Is(err, hydraclient.ErrNotFound) {
		return hydraError(err)
	}
	if err == nil && value(got.Owner) != Owner {
		return refuse(errors.New("같은 id의 클라이언트가 Hydra에 있고 owner가 다름"))
	}
	if pending(got) {
		// 지우지 못한 클라이언트는 이전 토큰과 함께 지우고 새로 만든다
		if err := s.end(ctx, c.ID, lastRead(got)); !errors.Is(err, errEnded) {
			return &Error{Transient: true, err: err}
		}
		got, err = hydraapi.OAuth2Client{}, hydraclient.ErrNotFound
	}
	if lastRead(got).After(at) {
		return nil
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
		var status *hydraclient.StatusError
		if errors.As(err, &status) && status.Status == http.StatusBadRequest {
			return refuse(fmt.Errorf("%w: %w", errRejected, err))
		}
	default:
		err = s.hydra.UpdateMetadata(ctx, c.ID, metadata)
	}
	if err != nil {
		return hydraError(err)
	}
	return nil
}

// documentError는 id의 문서를 가져오거나 읽거나 Hydra 클라이언트를 맞추지 못한 오류 err의 Error다.
func documentError(id string, err error) *Error {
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
