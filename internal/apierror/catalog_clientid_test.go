package apierror_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
)

func TestClientIDCatalog(t *testing.T) {
	tests := []struct {
		name string
		got  apierror.Response
		want apierror.Response
	}{
		{"ClientMetadataRefused 400", apierror.ClientMetadataRefused(http.StatusBadRequest).Response(), apierror.Response{
			http.StatusBadRequest, `{"error":{"id":"invalid_client","code":400,"status":"Bad Request",` +
				`"reason":"클라이언트를 확인할 수 없습니다."}}`}},
		{"ClientMetadataRefused 503", apierror.ClientMetadataRefused(http.StatusServiceUnavailable).Response(), apierror.Response{
			http.StatusServiceUnavailable, `{"error":{"id":"invalid_client","code":503,"status":"Service Unavailable",` +
				`"reason":"클라이언트를 확인할 수 없습니다."}}`}},
	}
	for _, tt := range tests {
		t.Run(tt.name+"의 상태와 본문은 정해 둔 값 그대로다", func(t *testing.T) {
			assert.Equal(t, tt.want, tt.got)
		})
	}
}
