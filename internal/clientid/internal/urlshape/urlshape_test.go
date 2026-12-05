package urlshape_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/urlshape"
)

func TestCheckAccepts(t *testing.T) {
	accepted := []struct{ name, clientID string }{
		{"라벨 둘인 호스트와 경로", "https://example.com/client"},
		{"하위 도메인과 여러 세그먼트 경로", "https://app.client.example.com/oauth/metadata.json"},
		{"xn-- 라벨", "https://xn--9n2bp8q.xn--3e0b707e/client"},
		{"숫자로 시작하는 라벨과 하이픈이 가운데 있는 라벨", "https://1st-app.example.com/client"},
		{"마지막 라벨에 숫자가 섞인 호스트", "https://example.c0m/client"},
		{"x로 시작하지만 수가 아닌 마지막 라벨", "https://example.0xg/client"},
		{"/로 끝나는 경로", "https://example.com/client/"},
		{"빈 세그먼트가 있는 경로", "https://example.com//client"},
		{"점이 들어간 세그먼트", "https://example.com/.well-known/client..json"},
		{"다른 글자의 퍼센트 인코딩", "https://example.com/client%41"},
		{"공백의 퍼센트 인코딩", "https://example.com/my%20client"},
		{"경로의 @", "https://example.com/@client"},
		{"63자 라벨", "https://" + strings.Repeat("a", 63) + ".com/client"},
		{"100자 호스트", "https://" + host(100) + "/client"},
		{"라벨 다섯 개인 호스트", "https://a.b.c.example.com/client"},
		{"2048자 주소", "https://example.com/" + strings.Repeat("a", 2048-len("https://example.com/"))},
		{"접미사와 이름만 같은 라벨", "https://local.example.com/client"},
		{"접미사 글자로 끝나지만 라벨 경계가 아닌 호스트", "https://app.mylocal/client"},
	}
	for _, a := range accepted {
		t.Run(a.name+"의 client_id는 받는다", func(t *testing.T) {
			assert.NoError(t, urlshape.Check(a.clientID))
		})
	}
}

func TestCheckRealDocuments(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "testdata", "*.json"))
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, file := range files {
		t.Run(filepath.Base(file)+"의 client_id는 받는다", func(t *testing.T) {
			body, err := os.ReadFile(file)
			require.NoError(t, err)
			var doc struct {
				ClientID string `json:"client_id"`
			}
			require.NoError(t, json.Unmarshal(body, &doc))
			assert.NoError(t, urlshape.Check(doc.ClientID))
		})
	}
}

// host는 라벨을 점으로 이어 길이가 n인 호스트 이름이다.
func host(n int) string {
	var b strings.Builder
	for b.Len() < n {
		if b.Len() > 0 {
			b.WriteByte('.')
		}
		b.WriteString(strings.Repeat("a", min(63, n-b.Len())))
	}
	return b.String()
}

// refusedURLs는 받지 않는 client_id다. 이름은 받지 않는 까닭이다.
var refusedURLs = []struct{ name, clientID string }{
	{"http 주소", "http://example.com/client"},
	{"대문자 스킴", "HTTPS://example.com/client"},
	{"https가 아닌 스킴", "ftp://example.com/client"},
	{"빈 문자열", ""},
	{"URL이 아닌 문자열", "client-123"},
	{"사용자 정보", "https://user@example.com/client"},
	{"사용자 정보와 비밀번호", "https://user:pass@example.com/client"},
	{"쿼리", "https://example.com/client?a=1"},
	{"? 하나뿐인 쿼리", "https://example.com/client?"},
	{"프래그먼트", "https://example.com/client#a"},
	{"# 하나뿐인 프래그먼트", "https://example.com/client#"},
	{"443 포트", "https://example.com:443/client"},
	{"다른 포트", "https://example.com:8443/client"},
	{": 뒤가 빈 포트", "https://example.com:/client"},
	{"경로 없음", "https://example.com"},
	{"/ 하나뿐인 경로", "https://example.com/"},
	{". 세그먼트", "https://example.com/./client"},
	{".. 세그먼트", "https://example.com/a/../client"},
	{"끝의 .. 세그먼트", "https://example.com/client/.."},
	{"끝의 . 세그먼트", "https://example.com/client/."},
	{"%2f", "https://example.com/a%2fclient"},
	{"%2F", "https://example.com/a%2Fclient"},
	{"%5c", "https://example.com/a%5cclient"},
	{"%5C", "https://example.com/a%5Cclient"},
	{"%2e", "https://example.com/%2e%2e/client"},
	{"%2E", "https://example.com/a%2Eclient"},
	{"%00", "https://example.com/a%00client"},
	{"%0d%0a", "https://example.com/a%0d%0aclient"},
	{"%1F", "https://example.com/a%1Fclient"},
	{"%7f", "https://example.com/a%7fclient"},
	{"%25", "https://example.com/a%2541"},
	{"끝의 %2e", "https://example.com/client%2e"},
	{"역슬래시", "https://example.com/a\\client"},
	{"공백", "https://example.com/a client"},
	{"탭", "https://example.com/a\tclient"},
	{"줄바꿈", "https://example.com/a\nclient"},
	{"NUL", "https://example.com/a\x00client"},
	{"DEL", "https://example.com/a\x7fclient"},
	{"ASCII가 아닌 경로", "https://example.com/클라이언트"},
	{"잘못된 퍼센트 인코딩", "https://example.com/a%zz"},
	{"다시 적으면 인코딩이 바뀌는 경로", "https://example.com/a\"b"},
	{"2049자 주소", "https://example.com/" + strings.Repeat("a", 2049-len("https://example.com/"))},
	{"IPv4 주소", "https://192.0.2.1/client"},
	{"IPv6 주소", "https://[2001:db8::1]/client"},
	{"IPv4를 담은 IPv6 주소", "https://[::ffff:192.0.2.1]/client"},
	{"10진수 정수 호스트", "https://3221225985/client"},
	{"16진수 정수 호스트", "https://0xc0000201/client"},
	{"8진수 정수 호스트", "https://030000000401/client"},
	{"줄인 점 표기 IPv4", "https://192.1/client"},
	{"16진수 라벨로 끝나는 점 표기", "https://192.0x1/client"},
	{"0x만 있는 마지막 라벨", "https://example.0x/client"},
	{"16진수 마지막 라벨", "https://example.0xff/client"},
	{"8진수 점 표기", "https://0300.0250.0.01/client"},
	{"숫자만 있는 마지막 라벨", "https://example.123/client"},
	{"대문자 호스트", "https://Example.com/client"},
	{"라벨 하나뿐인 호스트", "https://localhost/client"},
	{"점으로 끝나는 호스트", "https://example.com./client"},
	{"빈 라벨", "https://example..com/client"},
	{"점으로 시작하는 호스트", "https://.example.com/client"},
	{"하이픈으로 시작하는 라벨", "https://-app.example.com/client"},
	{"하이픈으로 끝나는 라벨", "https://app-.example.com/client"},
	{"밑줄이 있는 라벨", "https://my_app.example.com/client"},
	{"ASCII가 아닌 호스트", "https://例え.jp/client"},
	{"64자 라벨", "https://" + strings.Repeat("a", 64) + ".com/client"},
	{"101자 호스트", "https://" + host(101) + "/client"},
	{"라벨 여섯 개인 호스트", "https://a.b.c.d.example.com/client"},
	{"빈 호스트", "https:///client"},
}

func TestCheckRefuses(t *testing.T) {
	refused := refusedURLs
	for _, suffix := range []string{"localhost", "local", "internal", "lan", "home.arpa", "onion", "test", "invalid", "example", "arpa"} {
		refused = append(refused, struct{ name, clientID string }{"." + suffix + "로 끝나는 호스트", "https://app." + suffix + "/client"})
	}
	for _, r := range refused {
		t.Run(r.name+"의 client_id는 받지 않는다", func(t *testing.T) {
			assert.Error(t, urlshape.Check(r.clientID))
		})
	}
}
