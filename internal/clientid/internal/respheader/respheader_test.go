package respheader_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/onprem-hipster-timer/auth/internal/clientid/internal/respheader"
)

func TestMaxAge(t *testing.T) {
	cases := []struct {
		name   string
		values []string
		want   time.Duration
	}{
		{"Cache-Control이 없으면", nil, 0},
		{"max-age만 있으면", []string{"max-age=300"}, 300 * time.Second},
		{"다른 지시어와 함께 있으면", []string{"public, max-age=60, must-revalidate"}, 60 * time.Second},
		{"지시어 이름이 대문자이면", []string{"MAX-AGE=10"}, 10 * time.Second},
		{"값이 따옴표로 감싸여 있으면", []string{`max-age="20"`}, 20 * time.Second},
		{"헤더 줄이 나뉘어 있으면", []string{"public", "max-age=30"}, 30 * time.Second},
		{"max-age가 여럿이면", []string{"max-age=40, max-age=50"}, 40 * time.Second},
		{"max-age=0이면", []string{"max-age=0"}, 0},
		{"no-store가 있으면", []string{"no-store, max-age=300"}, 0},
		{"no-cache가 뒤에 있으면", []string{"max-age=300, no-cache"}, 0},
		{"no-cache가 다른 헤더 줄에 있으면", []string{"max-age=300", "No-Cache"}, 0},
		{"값이 음수이면", []string{"max-age=-1"}, 0},
		{"값이 정수가 아니면", []string{"max-age=1.5"}, 0},
		{"값이 비어 있으면", []string{"max-age="}, 0},
		{"값이 2^31보다 크면", []string{"max-age=99999999999999999999"}, (1 << 31) * time.Second},
		{"s-maxage만 있으면", []string{"s-maxage=300"}, 0},
	}
	for _, c := range cases {
		t.Run(c.name+" 유효 시간은 "+c.want.String()+"이다", func(t *testing.T) {
			assert.Equal(t, c.want, respheader.MaxAge(c.values))
		})
	}
}
