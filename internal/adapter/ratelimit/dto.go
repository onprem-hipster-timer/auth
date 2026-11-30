package ratelimit

import "time"

// memoryRecord는 키 하나의 받은 제출 시각(오래된 것부터)과 그 키를 센 창 길이다.
type memoryRecord struct {
	times  []time.Time
	window time.Duration
}
