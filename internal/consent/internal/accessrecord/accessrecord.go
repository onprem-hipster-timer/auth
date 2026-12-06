// Package accessrecord는 인가 서비스(internal/consent)가 클라이언트 승인과 철회마다 남기는 계정 접근 기록 줄을 쓴다. 줄은 접두사 없는
// JSON 객체 하나다.
package accessrecord

import (
	"encoding/json/v2"
	"io"
	"time"
)

// AddressHeader는 Envoy가 정한 클라이언트 주소를 담아 인가 서비스로 보내는 요청 헤더다. Envoy는 클라이언트가 보낸 같은 헤더를
// 지우고 다시 넣는다.
const AddressHeader = "X-Envoy-External-Address"

// Approved는 identity가 client에 scope를 주어 승인했다는 줄(client_approved)을 w에 쓴다. address는 클라이언트 주소이고 비어 있으면
// ip가 null이다.
func Approved(w io.Writer, identity, address, client string, scope []string) {
	if scope == nil {
		scope = []string{}
	}
	write(w, "client_approved", identity, address, client, scope)
}

// Revoked는 identity가 client에 준 승인을 철회했다는 줄(client_revoked)을 w에 쓴다. address는 Approved와 같다.
func Revoked(w io.Writer, identity, address, client string) {
	write(w, "client_revoked", identity, address, client, nil)
}

// write는 줄 하나를 한 번의 Write로 쓴다. w가 nil이면 쓰지 않는다. 쓰지 못해도 요청 처리에 영향을 주지 않도록 오류를 버린다.
func write(w io.Writer, event, identity, address, client string, scope []string) {
	if w == nil {
		return
	}
	l := line{
		Audit: "account_access", Event: event, IdentityID: identity,
		At: time.Now().UTC().Format(time.RFC3339), ClientID: client, Scope: scope,
	}
	if address != "" {
		l.IP = &address
	}
	out, err := json.Marshal(l)
	if err != nil {
		return
	}
	_, _ = w.Write(append(out, '\n'))
}
