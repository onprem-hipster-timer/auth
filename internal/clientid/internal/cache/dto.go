package cache

import "time"

// entry는 값 하나와 그 값을 버리는 시각이다.
type entry[V any] struct {
	value   V
	expires time.Time
}
