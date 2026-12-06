//go:build integration

package integration

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// totpCode는 base32 비밀 값 secret으로 지금 시각의 6자리 TOTP 코드(RFC 6238, 30초, SHA-1)를 만든다.
func totpCode(t *testing.T, secret string) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(secret))
	require.NoError(t, err)
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(time.Now().Unix()/30))
	mac := hmac.New(sha1.New, key)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	code := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", code%1000000)
}

// flowNodes는 플로우 응답 본문의 ui.nodes를 읽은 것이다.
type flowNodes struct {
	UI struct {
		Nodes []struct {
			Group      string `json:"group"`
			Attributes struct {
				ID   string `json:"id"`
				Name string `json:"name"`
				Text struct {
					Text    string `json:"text"`
					Context struct {
						Secrets []struct {
							Text string `json:"text"`
						} `json:"secrets"`
					} `json:"context"`
				} `json:"text"`
			} `json:"attributes"`
		} `json:"nodes"`
	} `json:"ui"`
}

// parseNodes는 플로우 응답 본문 body의 ui.nodes다.
func parseNodes(t *testing.T, body string) flowNodes {
	t.Helper()
	var f flowNodes
	require.NoError(t, json.Unmarshal([]byte(body), &f), "응답: %s", body)
	return f
}

// inputNames는 body의 ui.nodes 중 group 노드의 attributes.name이다.
func inputNames(t *testing.T, body, group string) []string {
	t.Helper()
	var names []string
	for _, n := range parseNodes(t, body).UI.Nodes {
		if n.Group == group && n.Attributes.Name != "" {
			names = append(names, n.Attributes.Name)
		}
	}
	return names
}

// turnstileHeader는 통과하는 X-Turnstile-Token(매번 다른 값)이다.
func turnstileHeader(label string) http.Header {
	return http.Header{"X-Turnstile-Token": {"accept-" + label + "-" + time.Now().Format(time.RFC3339Nano)}}
}

// enrolTOTP는 b의 세션으로 설정 플로우를 만들어 TOTP를 등록하고 그 비밀 값을 돌려준다.
func enrolTOTP(t *testing.T, b *browser) string {
	t.Helper()
	flow := newBrowserFlow(t, b, "settings", "")
	var secret string
	for _, n := range parseNodes(t, flow.raw.body).UI.Nodes {
		if n.Attributes.ID == "totp_secret_key" {
			secret = n.Attributes.Text.Text
		}
	}
	require.NotEmpty(t, secret, "totp_secret_key가 없음: %s", flow.raw.body)
	resp := flow.submitJSON(t, b, turnstileHeader("enrol"), map[string]any{"method": "totp", "totp_code": totpCode(t, secret)})
	require.Equal(t, 200, resp.status, "TOTP 등록 응답: %s", resp.body)
	return secret
}

// enrolRecoveryCodes는 b의 세션으로 복구 코드를 만들어 확정하고 그 코드를 돌려준다.
func enrolRecoveryCodes(t *testing.T, b *browser) []string {
	t.Helper()
	flow := newBrowserFlow(t, b, "settings", "")
	resp := flow.submitJSON(t, b, turnstileHeader("regenerate"), map[string]any{"method": "lookup_secret", "lookup_secret_regenerate": true})
	require.Equal(t, 200, resp.status, "복구 코드 생성 응답: %s", resp.body)
	var codes []string
	for _, n := range parseNodes(t, resp.body).UI.Nodes {
		for _, s := range n.Attributes.Text.Context.Secrets {
			codes = append(codes, s.Text)
		}
	}
	require.NotEmpty(t, codes, "복구 코드가 없음: %s", resp.body)
	resp = flow.submitJSON(t, b, turnstileHeader("confirm"), map[string]any{"method": "lookup_secret", "lookup_secret_confirm": true})
	require.Equal(t, 200, resp.status, "복구 코드 확정 응답: %s", resp.body)
	return codes
}

// secondStep은 b로 query(aal=aal2 포함)의 로그인 플로우를 만들어 body의 2단계 인증을 header와 함께 제출한 응답이다.
func secondStep(t *testing.T, b *browser, query string, header http.Header, body map[string]any) reply {
	t.Helper()
	return newBrowserFlow(t, b, "login", query).submitJSON(t, b, header, body)
}

// aal은 응답 본문의 session.authenticator_assurance_level이다.
func aal(t *testing.T, body string) string {
	t.Helper()
	var out struct {
		Session struct {
			AAL string `json:"authenticator_assurance_level"`
		} `json:"session"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &out), "응답: %s", body)
	return out.Session.AAL
}

// credentialTypes는 Kratos 관리 API가 답한 identity id의 자격 증명 종류다.
func credentialTypes(t *testing.T, id string) []string {
	t.Helper()
	var identity struct {
		Credentials map[string]any `json:"credentials"`
	}
	getJSON(t, kratosAdmin+"/admin/identities/"+id, &identity)
	var out []string
	for k := range identity.Credentials {
		out = append(out, k)
	}
	return out
}
