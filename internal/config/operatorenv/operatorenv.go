// Package operatorenv는 운영자가 Kratos, Hydra 설정을 바꾸는 파일(deploy/kratos/kratos.env, deploy/hydra/hydra.env)을
// 검사한다. 파일은 docker compose가 env_file로 읽는 것과 같은 해석기(compose-go의 dotenv)로 읽는다.
//
// Kratos와 Hydra는 환경 변수 이름을 소문자로 바꾸고 _를 .으로 바꾼 값이 설정 키(키 안의 _도 .으로 바꾼 값)와 같으면 그 키의
// 값으로 쓴다. 숫자 단계는 목록의 위치이고, 객체나 목록 키에는 JSON 값을 받는다. 그래서 이름을 같은 방법으로 바꿔 단계별로 비교하고,
// 바꿀 수 없는 설정 키와 같거나 그 키를 포함하거나 그 키 안에 있는 이름을 모두 거절한다.
package operatorenv

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/compose-spec/compose-go/v2/dotenv"
)

// Check는 path의 운영자 설정 파일이 rules를 지키는지 확인한다. 파일이 없으면 통과한다. 읽거나 해석할 수 없거나 규칙을 어기면
// 파일 이름, 변수 이름, 설정 키를 적은 한 줄 오류를 반환한다. 오류에는 값을 넣지 않는다.
func Check(path string, rules Rules) error {
	name := filepath.Base(path)
	dir := os.DirFS(filepath.Dir(path))
	info, err := fs.Stat(dir, name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("%s를 읽을 수 없음: %w", name, err)
	case !info.Mode().IsRegular():
		return fmt.Errorf("%s가 파일이 아님", path)
	}
	data, err := fs.ReadFile(dir, name)
	if err != nil {
		return fmt.Errorf("%s를 읽을 수 없음: %w", name, err)
	}
	vars, interpolated, err := parse(string(data))
	if err != nil {
		// 해석기의 오류는 그 줄의 내용을 담으므로 쓰지 않는다
		return fmt.Errorf("%s를 env_file 형식으로 읽을 수 없음", name)
	}
	return check(name, vars, interpolated, rules)
}

// parse는 env_file 내용의 변수와, 값이 docker compose의 환경 변수에 따라 달라지는(변수 참조, 값 없이 이름만 적은 줄) 변수
// 이름이다. docker compose의 환경 변수는 알 수 없으므로 값을 다르게 돌려주는 두 번의 해석으로 찾는다.
func parse(content string) (vars map[string]string, interpolated map[string]bool, err error) {
	read := func(value string) (map[string]string, error) {
		return dotenv.UnmarshalWithLookup(content, func(string) (string, bool) { return value, true })
	}
	vars, err = read("")
	if err != nil {
		return nil, nil, err
	}
	other, err := read("\x00")
	if err != nil {
		return nil, nil, err
	}
	interpolated = map[string]bool{}
	for k, v := range vars {
		interpolated[k] = other[k] != v
	}
	return vars, interpolated, nil
}

// check는 file의 변수 vars가 rules를 지키는지 확인한다. 이름 순서로 보고 처음 어긴 것을 반환한다.
func check(file string, vars map[string]string, interpolated map[string]bool, rules Rules) error {
	names := slices.Sorted(func(yield func(string) bool) {
		for k := range vars {
			if !yield(k) {
				return
			}
		}
	})
	seen := map[string]string{}
	for _, name := range names {
		key := strings.Join(segments(name), ".")
		if first, ok := seen[key]; ok {
			return fmt.Errorf("%s의 %s와 %s가 같은 설정(%s)을 가리킴", file, first, name, key)
		}
		seen[key] = name
		if err := checkName(file, name, rules); err != nil {
			return err
		}
	}
	return checkTogether(file, vars, interpolated, seen, rules.Together)
}

// checkName은 변수 name이 바꿀 수 없는 설정에 닿는지 확인한다.
func checkName(file, name string, rules Rules) error {
	n := segments(name)
	for _, key := range rules.Fixed {
		if overlaps(n, segments(key)) {
			return fmt.Errorf("%s의 %s: config가 정하는 설정(%s)을 바꾸므로 쓸 수 없음", file, name, key)
		}
	}
	for _, managed := range rules.Managed {
		if overlaps(n, segments(managed)) {
			return fmt.Errorf("%s의 %s: deploy/compose.yaml이 정하는 설정(%s)을 바꾸므로 쓸 수 없음", file, name, managed)
		}
	}
	for _, pair := range rules.Together {
		for _, key := range pair {
			if k := segments(key); len(n) < len(k) && slices.Equal(n, k[:len(n)]) {
				return fmt.Errorf("%s의 %s: 함께 설정하는 %s를 포함하므로 쓸 수 없음", file, name, envName(key))
			}
		}
	}
	return nil
}

// checkTogether는 짝의 한쪽만 설정했거나 두 값이 다르거나 값이 docker compose의 환경 변수에 따라 달라지는지 확인한다.
// seen은 설정 키(segments를 .으로 이은 값)마다 그 키를 설정한 변수 이름이다.
func checkTogether(
	file string, vars map[string]string, interpolated map[string]bool, seen map[string]string, pairs [][2]string,
) error {
	for _, pair := range pairs {
		a, aok := seen[strings.Join(segments(pair[0]), ".")]
		b, bok := seen[strings.Join(segments(pair[1]), ".")]
		if !aok && !bok {
			continue
		}
		together := fmt.Errorf("%s는 %s와 %s를 함께 같은 값으로 설정해야 함", file, envName(pair[0]), envName(pair[1]))
		if !aok || !bok {
			return together
		}
		for _, name := range []string{a, b} {
			if interpolated[name] {
				return fmt.Errorf("%s의 %s는 변수 참조 없이 값을 적어야 함", file, name)
			}
		}
		if !sameDuration(vars[a], vars[b]) {
			return together
		}
	}
	return nil
}

// sameDuration은 a와 b가 같은 기간인지 답한다. 기간으로 읽을 수 없으면 문자열이 같은지 본다.
func sameDuration(a, b string) bool {
	da, errA := time.ParseDuration(a)
	db, errB := time.ParseDuration(b)
	if errA != nil || errB != nil {
		return a == b
	}
	return da == db
}

// segments는 변수 이름이나 설정 키를 Kratos, Hydra와 같은 방법(소문자로 바꾸고 _를 .으로 바꿈)으로 바꿔 .으로 나눈 단계다.
func segments(name string) []string {
	return strings.Split(strings.ReplaceAll(strings.ToLower(name), "_", "."), ".")
}

// overlaps는 a와 b 중 하나가 다른 하나와 같거나 그 앞부분인지 답한다.
func overlaps(a, b []string) bool {
	n := min(len(a), len(b))
	return slices.Equal(a[:n], b[:n])
}

// envName은 설정 키 key를 가리키는 환경 변수 이름이다.
func envName(key string) string {
	return strings.ToUpper(strings.ReplaceAll(key, ".", "_"))
}
