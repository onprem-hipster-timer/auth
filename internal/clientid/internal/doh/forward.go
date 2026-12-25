package doh

import (
	"context"
	"log"
	"net"
)

// maxQueryBytes는 UDP로 받는 질의의 상한이다. 이름 하나를 묻는 질의는 512바이트를 넘지 않는다.
const maxQueryBytes = 512

// headerBytes는 DNS 메시지 헤더의 길이다(RFC 1035 4.1.1).
const headerBytes = 12

// Forward는 conn으로 받은 DNS 질의를 받은 그대로 endpoint에 보내고 답을 그대로 돌려준다. 질의 하나는 timeout까지 기다린다. 답을 받지
// 못한 질의에는 SERVFAIL로 답해 묻는 쪽이 더 기다리지 않게 한다. conn을 읽지 못하면(닫힌 경우 포함) 그 오류로 끝난다.
func (c *Client) Forward(conn net.PacketConn) error {
	for {
		query := make([]byte, maxQueryBytes)
		n, from, err := conn.ReadFrom(query)
		if err != nil {
			return err
		}
		if n < headerBytes {
			continue
		}
		go func() { _, _ = conn.WriteTo(c.answer(query[:n]), from) }()
	}
}

// answer는 질의 query의 답이다. 답을 받지 못하면 query를 SERVFAIL 응답으로 바꾼 것이다.
func (c *Client) answer(query []byte) []byte {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	answer, err := c.exchange(ctx, query)
	if err == nil {
		return answer
	}
	log.Printf("DNS over HTTPS로 답을 받지 못함: %v", err)
	query[2] |= 0x80                // QR: 응답
	query[3] = query[3]&0xf0 | 0x02 // RCODE: SERVFAIL
	return query
}
