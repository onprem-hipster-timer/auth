package hydraclient_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/hydraclient"
	"github.com/onprem-hipster-timer/auth/internal/ory/hydraapi"
)

const clientID = "https://app.example.com/oauth/client.json"

// seen은 관리 API 자리의 서버가 받은 요청 하나다.
type seen struct {
	method, rawPath, contentType, body string
}

// adminAPI는 받은 요청을 기록하고 status와 body로 답하는 관리 API 자리의 서버다.
func adminAPI(t *testing.T, status int, body string) (*hydraclient.Client, *[]seen) {
	t.Helper()
	var requests []seen
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		requests = append(requests, seen{r.Method, r.URL.EscapedPath(), r.Header.Get("Content-Type"), string(data)})
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return hydraclient.New(server.URL, server.Client()), &requests
}

func ptr[T any](v T) *T { return &v }

func TestClient(t *testing.T) {
	t.Run("클라이언트를 읽을 때 id의 /까지 이스케이프한 경로 하나로 요청한다", func(t *testing.T) {
		c, requests := adminAPI(t, 200, `{"client_id":"`+clientID+`","owner":"o","unknown":1}`)
		got, err := c.Get(t.Context(), clientID)
		require.NoError(t, err)
		assert.Equal(t, clientID, *got.ClientId)
		assert.Equal(t, "o", *got.Owner)
		assert.Equal(t, []seen{{"GET", "/admin/clients/https:%2F%2Fapp.example.com%2Foauth%2Fclient.json", "", ""}}, *requests)
	})
	t.Run("클라이언트를 만들 때 본문을 JSON으로 보낸다", func(t *testing.T) {
		c, requests := adminAPI(t, 201, `{}`)
		require.NoError(t, c.Create(t.Context(), hydraapi.OAuth2Client{ClientId: ptr(clientID)}))
		assert.Equal(t, []seen{{"POST", "/admin/clients", "application/json", `{"client_id":"` + clientID + `"}`}}, *requests)
	})
	t.Run("클라이언트를 바꿀 때 id의 경로에 본문을 JSON으로 보낸다", func(t *testing.T) {
		c, requests := adminAPI(t, 200, `{}`)
		require.NoError(t, c.Update(t.Context(), clientID, hydraapi.OAuth2Client{ClientName: ptr("앱")}))
		assert.Equal(t, []seen{{"PUT", "/admin/clients/https:%2F%2Fapp.example.com%2Foauth%2Fclient.json",
			"application/json", `{"client_name":"앱"}`}}, *requests)
	})
}

func TestClientDelete(t *testing.T) {
	t.Run("클라이언트를 지울 때 id의 경로에 본문 없이 보낸다", func(t *testing.T) {
		c, requests := adminAPI(t, 204, "")
		require.NoError(t, c.Delete(t.Context(), clientID))
		assert.Equal(t, []seen{{"DELETE", "/admin/clients/https:%2F%2Fapp.example.com%2Foauth%2Fclient.json", "", ""}}, *requests)
	})
}

func TestClientErrors(t *testing.T) {
	t.Run("404는 ErrNotFound다", func(t *testing.T) {
		c, _ := adminAPI(t, 404, `{}`)
		_, err := c.Get(t.Context(), clientID)
		assert.ErrorIs(t, err, hydraclient.ErrNotFound)
	})
	t.Run("409는 ErrConflict다", func(t *testing.T) {
		c, _ := adminAPI(t, 409, `{}`)
		assert.ErrorIs(t, c.Create(t.Context(), hydraapi.OAuth2Client{}), hydraclient.ErrConflict)
	})
	t.Run("그 밖의 2xx가 아닌 상태는 그 상태의 StatusError다", func(t *testing.T) {
		for _, status := range []int{400, 500, 503} {
			c, _ := adminAPI(t, status, `{}`)
			var statusErr *hydraclient.StatusError
			require.ErrorAs(t, c.Update(t.Context(), clientID, hydraapi.OAuth2Client{}), &statusErr)
			assert.Equal(t, status, statusErr.Status)
		}
	})
	t.Run("연결하지 못하면 오류다", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		server.Close()
		_, err := hydraclient.New(server.URL, http.DefaultClient).Get(t.Context(), clientID)
		require.Error(t, err)
		assert.NotErrorIs(t, err, hydraclient.ErrNotFound)
	})
	t.Run("본문을 클라이언트로 읽을 수 없으면 오류다", func(t *testing.T) {
		c, _ := adminAPI(t, 200, `[]`)
		_, err := c.Get(t.Context(), clientID)
		require.Error(t, err)
	})
}
