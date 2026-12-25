package extproc

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"html"
	"mime"
	"net/url"
	"slices"
	"strings"

	"encoding/json/jsontext"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocconfigv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// hydraResponse는 policy 서비스가 응답을 고치는 Hydra 요청의 종류다.
type hydraResponse int

const (
	notRewritten          hydraResponse = iota
	authorizationResponse               // 인가 엔드포인트(layout.HydraAuthPath)
	discoveryDocument                   // discovery 문서(layout.DiscoveryPaths)
	tokenRequest                        // 토큰 엔드포인트(layout.HydraTokenPath). 응답은 고치지 않고 요청 본문을 고친다
)

// discoveryFields는 discovery 문서에 더하는 필드다. 문서에 이미 있는 필드는 바꾸지 않는다.
var discoveryFields = []discoveryField{
	// 인가 응답에 iss를 더한다(onHydraResponseHeaders)
	{Name: "authorization_response_iss_parameter_supported", Value: "true"},
}

// removedDiscoveryFields는 discovery 문서에서 빼는 필드다. Envoy가 Hydra로 전달하지 않는 기기 인가와 credentials 엔드포인트의 주소와
// 설명이며, Hydra는 설정과 상관없이 이 필드를 문서에 넣는다.
var removedDiscoveryFields = []string{
	"device_authorization_endpoint", "credentials_endpoint_draft_00", "credentials_supported_draft_00",
}

// clientIDMetadataField는 ClientIDs가 있을 때 discovery 문서에 더하는 필드다(draft-ietf-oauth-client-id-metadata-document).
var clientIDMetadataField = discoveryField{Name: "client_id_metadata_document_supported", Value: "true"}

// onHydraRequestHeaders는 Hydra로 가는 요청 헤더의 응답이다. 응답을 고치는 요청(path의 경로가 layout.HydraAuthPath나
// layout.DiscoveryPaths, 끝 슬래시 하나 허용)이면 r에 종류를 적고 응답 헤더를 받도록 켠다. ClientIDs가 있으면 인가 요청과
// 토큰 요청(layout.HydraTokenPath)을 onClientIDRequestHeaders로 먼저 보고, 본문을 볼 요청은 본문을 받도록 켠다.
func (s *Server) onHydraRequestHeaders(
	ctx context.Context, r *request, headers *corev3.HeaderMap, endOfStream bool,
) *extprocv3.ProcessingResponse {
	p, _, _ := strings.Cut(header(headers, ":path"), "?")
	p = strings.TrimSuffix(p, "/")
	switch {
	case p == layout.HydraAuthPath:
		r.hydra = authorizationResponse
	case slices.Contains(layout.DiscoveryPaths, p):
		r.hydra = discoveryDocument
	case p == layout.HydraTokenPath && s.ClientIDs != nil:
		r.hydra = tokenRequest
	default:
		return continueRequestHeaders(nil, nil)
	}
	mode := &extprocconfigv3.ProcessingMode{}
	if r.hydra != tokenRequest {
		mode.ResponseHeaderMode = extprocconfigv3.ProcessingMode_SEND
	}
	if s.ClientIDs == nil || r.hydra == discoveryDocument {
		return continueRequestHeaders(nil, mode)
	}
	common, refusal := s.onClientIDRequestHeaders(ctx, r, headers, endOfStream)
	if refusal != nil {
		return refusal
	}
	if r.readsBody {
		mode.RequestBodyMode = extprocconfigv3.ProcessingMode_BUFFERED
	}
	return continueRequestHeaders(common, mode)
}

// onHydraResponseHeaders는 응답을 고치는 Hydra 요청의 응답 헤더에 답한다.
//
//   - 인가 엔드포인트의 303 응답: Hydra가 클라이언트의 redirect_uri로 보내는 인가 응답이다(성공과 오류). Location에 iss를
//     더한다(withIssuer). Hydra는 로그인 화면, 인가 서비스, 자신의 오류 화면으로는 302로 보낸다
//   - 인가 엔드포인트의 200 HTML 응답: response_mode form_post의 인가 응답이다. 본문을 받아 iss 입력을 더한다(withIssuerInput)
//   - discovery 문서의 200 응답: 본문을 받아 removedDiscoveryFields를 빼고 discoveryFields를 더한다(withDiscoveryFields)
//
// 본문을 받는 응답은 Content-Encoding이 없을 때만 고친다. Envoy는 응답 본문 단계의 헤더 변경을 적용하지 않으므로, 본문을 받기
// 전에 Content-Length를 지운다. Envoy는 Content-Length 없이 본문을 내보낸다(HTTP/1.1은 chunked).
func (s *Server) onHydraResponseHeaders(r *request, headers *corev3.HeaderMap) *extprocv3.ProcessingResponse {
	status := header(headers, ":status")
	media, _, _ := mime.ParseMediaType(header(headers, contentTypeHeader))
	plain := header(headers, "content-encoding") == ""
	switch {
	case r.hydra == authorizationResponse && status == "303":
		original := header(headers, "location")
		location, _ := withIssuer(r.authorization.Location(original), s.Issuer)
		if location == original {
			return continueResponseHeaders()
		}
		set := []*corev3.HeaderValueOption{headerValue("location", location)}
		return changingResponseHeaders(&extprocv3.HeaderMutation{SetHeaders: set}, nil)
	case status == "200" && plain &&
		(r.hydra == authorizationResponse && media == "text/html" || r.hydra == discoveryDocument):
		buffered := &extprocconfigv3.ProcessingMode{ResponseBodyMode: extprocconfigv3.ProcessingMode_BUFFERED}
		return changingResponseHeaders(&extprocv3.HeaderMutation{RemoveHeaders: []string{"content-length"}}, buffered)
	}
	return continueResponseHeaders()
}

// changingResponseHeaders는 응답 헤더를 mutation으로 바꾸고 mode로 다음 단계를 설정해 계속 진행하는 메시지다.
func changingResponseHeaders(
	mutation *extprocv3.HeaderMutation, mode *extprocconfigv3.ProcessingMode,
) *extprocv3.ProcessingResponse {
	return &extprocv3.ProcessingResponse{
		Response: &extprocv3.ProcessingResponse_ResponseHeaders{ResponseHeaders: &extprocv3.HeadersResponse{
			Response: &extprocv3.CommonResponse{HeaderMutation: mutation},
		}},
		ModeOverride: mode,
	}
}

// onHydraResponseBody는 onHydraResponseHeaders가 받기로 한 응답 본문에 답한다.
func (s *Server) onHydraResponseBody(r *request, body []byte) *extprocv3.ProcessingResponse {
	out := body
	switch r.hydra {
	case authorizationResponse:
		out = withIssuerInput(body, s.Issuer)
	case discoveryDocument:
		out = withDiscoveryFields(body, s.discoveryFields())
	}
	common := &extprocv3.CommonResponse{}
	if !bytes.Equal(out, body) {
		common.BodyMutation = &extprocv3.BodyMutation{Mutation: &extprocv3.BodyMutation_Body{Body: out}}
	}
	return &extprocv3.ProcessingResponse{Response: &extprocv3.ProcessingResponse_ResponseBody{
		ResponseBody: &extprocv3.BodyResponse{Response: common},
	}}
}

// withIssuer는 Hydra가 클라이언트의 redirect_uri로 보내는 인가 응답의 주소 location에 iss=issuer를 더한 주소다. 응답 값이
// 프래그먼트에 있으면(response_mode fragment, redirect_uri에는 프래그먼트가 없다) 프래그먼트 끝에, 아니면 쿼리 문자열 끝에
// 더하고 나머지는 바꾸지 않는다. location이 비었거나 iss가 이미 있으면 changed가 false다.
func withIssuer(location, issuer string) (string, bool) {
	rest, fragment, inFragment := strings.Cut(location, "#")
	params := fragment
	if !inFragment {
		_, params, _ = strings.Cut(rest, "?")
	}
	if values, _ := url.ParseQuery(params); location == "" || values.Has("iss") {
		return location, false
	}
	separator := "&"
	switch {
	case params != "":
	case inFragment || strings.Contains(rest, "?"):
		separator = ""
	default:
		separator = "?"
	}
	return location + separator + "iss=" + url.QueryEscape(issuer), true
}

// withIssuerInput은 Hydra의 form_post 인가 응답 HTML body의 마지막 </form> 앞에 iss=issuer인 hidden 입력을 더한 HTML이다.
// </form>이 없거나 name="iss" 입력이 이미 있으면 body 그대로다.
func withIssuerInput(body []byte, issuer string) []byte {
	end := bytes.LastIndex(body, []byte("</form>"))
	if end < 0 || bytes.Contains(body, []byte(`name="iss"`)) {
		return body
	}
	input := `<input type="hidden" name="iss" value="` + html.EscapeString(issuer) + `"/>`
	return slices.Concat(body[:end], []byte(input), body[end:])
}

// discoveryFields는 s가 discovery 문서에 더하는 필드다. ClientIDs가 있으면 clientIDMetadataField를 더한다.
func (s *Server) discoveryFields() []discoveryField {
	if s.ClientIDs == nil {
		return discoveryFields
	}
	return append(slices.Clone(discoveryFields), clientIDMetadataField)
}

// withDiscoveryFields는 JSON 객체 body에서 removedDiscoveryFields를 빼고 끝에 fields 중 body에 없는 필드를 더한 문서다. 나머지 필드는
// 받은 순서와 표기대로 둔다.
// JSON 객체가 아니면 body 그대로다.
func withDiscoveryFields(body []byte, fields []discoveryField) []byte {
	var document map[string]jsontext.Value
	if json.Unmarshal(body, &document) != nil || document == nil {
		return body
	}
	object := bytes.TrimRight(body, " \t\r\n")
	tail := body[len(object):]
	for _, name := range removedDiscoveryFields {
		if _, ok := document[name]; ok {
			object = withoutField(object, name)
			delete(document, name)
		}
	}
	out := slices.Clone(object[:len(object)-1])
	empty := len(document) == 0
	for _, f := range fields {
		if _, ok := document[f.Name]; ok {
			continue
		}
		if !empty {
			out = append(out, ',')
		}
		name, _ := json.Marshal(f.Name)
		out = append(append(append(out, name...), ':'), f.Value...)
		empty = false
	}
	return append(append(out, '}'), tail...)
}

// withoutField는 올바른 JSON 객체 object의 맨 바깥에서 이름이 name인 필드와 그 앞(맨 앞의 필드이면 뒤)의 쉼표를 뺀 객체다.
func withoutField(object []byte, name string) []byte {
	dec := jsontext.NewDecoder(bytes.NewReader(object))
	_, _ = dec.ReadToken()
	first := dec.InputOffset()
	for dec.PeekKind() == '"' {
		start := dec.InputOffset()
		key, _ := dec.ReadToken()
		found := key.String() == name
		_ = dec.SkipValue()
		if !found {
			continue
		}
		rest := object[dec.InputOffset():]
		if start == first {
			rest = bytes.TrimLeft(rest, " \t\r\n,")
		}
		return slices.Concat(object[:start], rest)
	}
	return object
}
