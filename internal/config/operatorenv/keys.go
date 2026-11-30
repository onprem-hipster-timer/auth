package operatorenv

import (
	"encoding/json"
	"maps"
	"slices"
)

// Keys는 추가 설정(JSON 객체) config가 값을 정하는 설정 키다. 객체가 아닌 값(목록 포함)이 있는 키를 정렬해 돌려준다.
func Keys(config []byte) ([]string, error) {
	var root map[string]any
	if err := json.Unmarshal(config, &root); err != nil {
		return nil, err
	}
	var keys []string
	var walk func(prefix string, m map[string]any)
	walk = func(prefix string, m map[string]any) {
		for _, k := range slices.Sorted(maps.Keys(m)) {
			key := prefix + k
			if child, ok := m[k].(map[string]any); ok {
				walk(key+".", child)
				continue
			}
			keys = append(keys, key)
		}
	}
	walk("", root)
	return keys, nil
}
