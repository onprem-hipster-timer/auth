package extproc

import (
	"bytes"
	"context"
	"log"
	"net/http"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/clientid/oauthflow"
	"github.com/onprem-hipster-timer/auth/internal/clientid/tempclaudecoderedirect"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// ClientIDs는 client_id가 https 주소인 인가 요청과 토큰 요청을 Hydra로 넘기기 전에 다룬다(oauthflow.Service).
type ClientIDs interface {
	// Authorize는 본문 없는 인가 요청의 :path를 보고 Hydra로 넘길 때 바꿀 것을 돌려준다. 받지 않는 요청이면 *oauthflow.Error다
	Authorize(ctx context.Context, path string) (tempclaudecoderedirect.Authorization, error)
	// AuthorizeForm은 본문이 있는 인가 요청의 :path, Content-Type, 본문을 보고, 받지 않는 요청이면 *oauthflow.Error다
	AuthorizeForm(path, contentType string, body []byte) error
	// Token은 토큰 요청의 Content-Type, Authorization, 본문을 보고 요청한 클라이언트를 지금 문서에 맞춘 뒤 Hydra로 넘길 본문을 돌려준다.
	// 넘기지 않을 요청이면 *oauthflow.Error다
	Token(ctx context.Context, contentType, authorization string, body []byte) ([]byte, error)
}

// onClientIDRequestHeaders는 ClientIDs가 있을 때 인가 요청과 토큰 요청의 헤더를 본다. 받지 않는 요청이면 거절하는 응답이고, 받으면 nil이다.
// 본문을 볼 요청(GET, HEAD가 아닌 인가 요청과 POST 토큰 요청 중 본문이 있는 것)이면 r.readsBody를 켠다. 본문 없는 GET, HEAD 인가
// 요청에서 ClientIDs가 정한 것은 r.authorization에 담는다.
func (s *Server) onClientIDRequestHeaders(
	ctx context.Context, r *request, headers *corev3.HeaderMap, endOfStream bool,
) *extprocv3.ProcessingResponse {
	method, path := header(headers, ":method"), header(headers, ":path")
	r.Path, r.ContentType = path, header(headers, contentTypeHeader)
	switch {
	case r.hydra == tokenRequest:
		r.tokenAuthorization = header(headers, "authorization")
		r.readsBody = method == http.MethodPost && !endOfStream
	case method != http.MethodGet && method != http.MethodHead && !endOfStream:
		r.readsBody = true
	case method != http.MethodGet && method != http.MethodHead:
		return clientIDRefusal(s.ClientIDs.AuthorizeForm(path, r.ContentType, nil))
	default:
		var err error
		r.authorization, err = s.ClientIDs.Authorize(ctx, path)
		return clientIDRefusal(err)
	}
	return nil
}

// onClientIDRequestBody는 onClientIDRequestHeaders가 받기로 한 본문에 답한다.
func (s *Server) onClientIDRequestBody(ctx context.Context, r *request, body []byte) *extprocv3.ProcessingResponse {
	if r.hydra == authorizationResponse {
		if refusal := clientIDRefusal(s.ClientIDs.AuthorizeForm(r.Path, r.ContentType, body)); refusal != nil {
			return refusal
		}
	} else if out, err := s.ClientIDs.Token(ctx, r.ContentType, r.tokenAuthorization, body); err != nil {
		return tokenRefusal(err)
	} else if !bytes.Equal(out, body) {
		return continueRequestBody(replacingBody(out))
	}
	return continueRequestBody(&extprocv3.CommonResponse{})
}

// clientIDRefusal은 err가 nil이 아니면 그 까닭을 기록하고 apierror.ClientMetadataRefused로 답하는 메시지다. 다시 시도하면 넘길
// 수도 있는 실패는 503, 그 밖에는 400이다.
func clientIDRefusal(err error) *extprocv3.ProcessingResponse {
	if err == nil {
		return nil
	}
	log.Printf("client_id 문서로 확인하지 못한 인가 요청: %v", err)
	return refusalResponse(&policy.Refusal{
		Response: apierror.ClientMetadataRefused(oauthflow.Status(err)).Response(),
		Headers:  []policy.Header{{Name: contentTypeHeader, Value: "application/json"}},
	})
}

// tokenRefusal은 넘기지 않은 까닭 err를 기록하고 토큰 요청에 OAuth 2.0 오류 형식(RFC 6749 5.2)으로 답하는 메시지다. 다시 시도하면 넘길
// 수도 있는 실패는 503, 그 밖에는 400이다.
func tokenRefusal(err error) *extprocv3.ProcessingResponse {
	log.Printf("Hydra로 넘기지 않은 토큰 요청: %v", err)
	headers := []*corev3.HeaderValueOption{
		headerValue(contentTypeHeader, "application/json"),
		headerValue("cache-control", "no-store"),
		headerValue("pragma", "no-cache"),
	}
	if oauthflow.Status(err) == http.StatusServiceUnavailable {
		headers = append(headers, headerValue("retry-after", "60"))
		return immediate(http.StatusServiceUnavailable, `{"error":"temporarily_unavailable"}`, headers...)
	}
	return immediate(http.StatusBadRequest, `{"error":"invalid_client"}`, headers...)
}
