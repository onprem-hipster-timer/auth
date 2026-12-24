package oauthflow

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/onprem-hipster-timer/auth/internal/clientid"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/hydraclient"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/keyset"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
)

// tokenSyncTimeout은 토큰 요청 하나가 문서를 다시 읽고 Hydra 클라이언트를 맞추기를 기다리는 시간이다.
const tokenSyncTimeout = 10 * time.Second

// loadTimeout은 문서와 키 집합을 가져와 Hydra 클라이언트를 맞추는 시간의 상한이다. Envoy가 policy 서비스의 답을 기다리는
// 시간(layout.MessageTimeout) 안에 끝난다.
const loadTimeout = 24 * time.Second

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

// load는 id의 문서와 키 집합으로 Hydra 클라이언트를 맞춘 뒤(read) 기억한다. 실패하면 실패한 것을 FailureAge 동안 기억한다.
func (s *Service) load(ctx context.Context, id string) (clientid.Client, error) {
	ctx, cancel := context.WithTimeout(ctx, loadTimeout)
	defer cancel()
	c, maxAge, err := s.read(ctx, id)
	if err != nil {
		s.failed.Put(id, struct{}{}, FailureAge)
		return clientid.Client{}, documentError(id, err)
	}
	s.clients.Put(id, c, cacheAge(maxAge))
	return c, nil
}

// read는 id의 문서를 가져와 읽고, private_key_jwt이면 jwks_uri의 키도 가져와 읽은 뒤(keys), 등록 가능 도메인을 물은
// 결과(newDomain)와 함께 Hydra 클라이언트를 맞춘다. maxAge는 두 응답의 max-age 중 작은 것이다.
func (s *Service) read(ctx context.Context, id string) (c clientid.Client, maxAge time.Duration, err error) {
	doc, err := s.fetcher.Fetch(ctx, id)
	if err != nil {
		return c, 0, err
	}
	if c, err = clientid.Parse(id, doc.Body); err != nil {
		return c, 0, err
	}
	maxAge = doc.MaxAge
	var keys []hydraapi.JsonWebKey
	if c.Auth.Method == clientid.AuthPrivateKeyJWT {
		var keysAge time.Duration
		if keys, keysAge, err = s.keys(ctx, c); err != nil {
			return c, 0, fmt.Errorf("jwks_uri %q: %w", c.Auth.KeysURI, err)
		}
		maxAge = min(maxAge, keysAge)
	}
	return c, maxAge, s.sync(ctx, hydraClient(c, keys, s.settings, s.newDomain(ctx, id)))
}

// keys는 c의 jwks_uri에서 가져온 키 집합 중 Hydra에 등록할 키(keyset.Parse)와 응답의 max-age다.
func (s *Service) keys(ctx context.Context, c clientid.Client) ([]hydraapi.JsonWebKey, time.Duration, error) {
	doc, err := s.fetcher.FetchKeys(ctx, c.ID, c.Auth.KeysURI)
	if err != nil {
		return nil, 0, err
	}
	keys, err := keyset.Parse(doc.Body)
	return keys, doc.MaxAge, err
}

// cacheAge는 max-age가 maxAge인 문서를 다시 쓰는 시간이다. MinCacheAge에서 MaxCacheAge 사이로 맞춘다.
func cacheAge(maxAge time.Duration) time.Duration {
	return min(max(maxAge, MinCacheAge), MaxCacheAge)
}

// refresh는 기억한 문서가 없는 id(isURL)가 이 패키지가 Hydra에 만든 클라이언트이면 문서를 다시 읽어 맞춘다(client). 인가 요청 없이
// 리프레시 토큰만 쓰는 클라이언트의 키, 서명 알고리즘도 이때 바뀐다. 맞추지 못하면 까닭을 기록하고 Hydra 클라이언트를 그대로 둔다.
// 맞추지 못한 뒤 FailureAge 동안은 다시 해 보지 않는다.
func (s *Service) refresh(ctx context.Context, id string) {
	if _, ok := s.clients.Get(id); ok {
		return
	}
	if _, failed := s.failed.Get(id); failed {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, tokenSyncTimeout)
	defer cancel()
	// Hydra에 없는 클라이언트는 토큰을 받을 수 없으므로 문서를 가져오지 않는다
	if got, err := s.hydra.Get(ctx, id); err != nil || value(got.Owner) != Owner {
		return
	}
	if _, err := s.client(ctx, id); err != nil {
		log.Printf("토큰 요청에서 문서로 맞추지 못한 클라이언트: %v", err)
	}
}

// sync는 Hydra에 want와 같은 클라이언트가 있게 한다. 마지막으로 맞춘 값과 같으면 부르지 않는다. 없으면 만들고, 다르면 바꾼다.
// 같은 id의 클라이언트의 owner가 Owner가 아니면 바꾸지 않고 오류다.
func (s *Service) sync(ctx context.Context, want hydraapi.OAuth2Client) error {
	id := *want.ClientId
	key := fingerprint(want)
	if last, ok := s.synced.Get(id); ok && last == key {
		return nil
	}
	got, err := s.hydra.Get(ctx, id)
	switch {
	case errors.Is(err, hydraclient.ErrNotFound):
		err = s.hydra.Create(ctx, want)
	case err != nil:
	case got.Owner == nil || *got.Owner != Owner:
		return refuse(errors.New("같은 id의 클라이언트가 Hydra에 있고 owner가 다름"))
	case fingerprint(got) != key:
		err = s.hydra.Update(ctx, id, want)
	}
	if err != nil {
		return hydraError(err)
	}
	s.synced.Put(id, key, MaxCacheAge)
	return nil
}

// documentError는 id의 문서나 키 집합을 가져오거나 읽거나 Hydra 클라이언트를 맞추지 못한 오류 err의 Error다.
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
