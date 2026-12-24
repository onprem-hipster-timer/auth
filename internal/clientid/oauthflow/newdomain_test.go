package oauthflow_test

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientidtest"
	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/doh"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
)

// newDomainEnv는 이름을 names와 status로 답하는 DNS over HTTPS 리스너 자리에 묻는 env와 그 자리가 질의받은 이름을 돌려준다.
func newDomainEnv(t *testing.T, names map[string]string, status int) (*env, func() []string) {
	t.Helper()
	handler, asked := clientidtest.DoH(names, status)
	listener := httptest.NewServer(handler)
	t.Cleanup(listener.Close)
	e := newEnv(t, callback)
	e.service.NewDomains = doh.New(listener.URL, time.Second)
	return e, asked
}

// storedNewDomain은 Hydra 클라이언트 metadata의 MetadataNewDomain 값이다.
func storedNewDomain(t *testing.T, e *env) any {
	t.Helper()
	metadata, ok := e.hydra.stored()["metadata"].(map[string]any)
	require.True(t, ok, "metadata %v", e.hydra.stored()["metadata"])
	return metadata[oauthflow.MetadataNewDomain]
}

func TestAuthorizeNewDomain(t *testing.T) {
	for name, c := range map[string]struct {
		names  map[string]string
		status int
		want   string
	}{
		"사용할 수 있는 주소로 답하면 no다":                {map[string]string{docHost: "192.0.2.1"}, http.StatusOK, oauthflow.NewDomainNo},
		"등록 가능 도메인에 주소가 없어도 호스트에 주소가 있으면 no다": {map[string]string{docHost: "192.0.2.1"}, http.StatusOK, oauthflow.NewDomainNo},
		"이름이 없다고 답하면 yes다":                    {map[string]string{"example.com": "192.0.2.1"}, http.StatusOK, oauthflow.NewDomainYes},
		"0.0.0.0으로 답하면 yes다":                  {map[string]string{docHost: "0.0.0.0"}, http.StatusOK, oauthflow.NewDomainYes},
		"resolver가 오류 상태로 답하면 unknown이다":      {nil, http.StatusInternalServerError, oauthflow.NewDomainUnknown},
	} {
		t.Run("client_id 호스트를 물어 "+name+"이고 인가 요청은 넘긴다", func(t *testing.T) {
			e, asked := newDomainEnv(t, c.names, c.status)
			_, err := e.service.Authorize(t.Context(), authPath(callback))
			require.NoError(t, err)
			assert.Equal(t, c.want, storedNewDomain(t, e))
			assert.Contains(t, asked(), docHost+".")
			assert.NotContains(t, asked(), "example.com.")
		})
	}
	t.Run("기억한 문서를 다시 쓰는 동안은 다시 묻지 않는다", func(t *testing.T) {
		e, asked := newDomainEnv(t, map[string]string{docHost: "192.0.2.1"}, http.StatusOK)
		for range 3 {
			_, err := e.service.Authorize(t.Context(), authPath(callback))
			require.NoError(t, err)
		}
		assert.Len(t, asked(), 2, "A, AAAA 질의 %v", asked())
	})
	t.Run("묻는 주소가 없으면 묻지 않고 unknown이다", func(t *testing.T) {
		e := newEnv(t, callback)
		_, err := e.service.Authorize(t.Context(), authPath(callback))
		require.NoError(t, err)
		assert.Equal(t, oauthflow.NewDomainUnknown, storedNewDomain(t, e))
	})
	t.Run("문서를 받지 못하면 묻지 않는다", func(t *testing.T) {
		e, asked := newDomainEnv(t, map[string]string{docHost: "192.0.2.1"}, http.StatusOK)
		e.doc.set(404, "", "")
		_, err := e.service.Authorize(t.Context(), authPath(callback))
		requireRefused(t, err, false)
		assert.Empty(t, asked())
	})
}

func TestNewDomainOf(t *testing.T) {
	for name, c := range map[string]struct {
		metadata any
		want     string
	}{
		"yes":                {map[string]any{oauthflow.MetadataNewDomain: "yes"}, oauthflow.NewDomainYes},
		"no":                 {map[string]any{oauthflow.MetadataNewDomain: "no"}, oauthflow.NewDomainNo},
		"정하지 않은 문자열":         {map[string]any{oauthflow.MetadataNewDomain: "other"}, oauthflow.NewDomainUnknown},
		"문자열이 아닌 값":          {map[string]any{oauthflow.MetadataNewDomain: true}, oauthflow.NewDomainUnknown},
		"new_domain이 없는 객체":  {map[string]any{}, oauthflow.NewDomainUnknown},
		"객체가 아닌 metadata":    {"yes", oauthflow.NewDomainUnknown},
		"metadata가 없는 클라이언트": {nil, oauthflow.NewDomainUnknown},
	} {
		t.Run(name+"이면 "+c.want+"이다", func(t *testing.T) {
			assert.Equal(t, c.want, oauthflow.NewDomainOf(c.metadata))
		})
	}
}

func TestNewLocalNewDomains(t *testing.T) {
	for endpoint, asks := range map[string]bool{"https://dns.example.net/dns-query": true, "": false} {
		t.Run("CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER가 "+strconv.Quote(endpoint)+"이면 묻는지는 "+strconv.FormatBool(asks)+"다", func(t *testing.T) {
			t.Setenv("CLIENT_ID_METADATA_NEW_DOMAIN_RESOLVER", endpoint)
			assert.Equal(t, asks, oauthflow.NewLocal(clientconfig.Default()).NewDomains != nil)
		})
	}
}
