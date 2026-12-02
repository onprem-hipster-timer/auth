// Package settings는 환경 변수, deploy/env.example, Kratos·Hydra 추가 설정, 고정 설정, 훅 시점의 표를 만든다.
package settings

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/onprem-hipster-timer/auth/cmd/docgen/internal/docformat"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// Env는 policy 이미지가 읽는 환경 변수 표다.
func Env() [][]string {
	rows := [][]string{{"이름", "읽는 곳", "기본값", "설명"}}
	for _, list := range []struct {
		reader string
		vars   []envvar.Var
	}{
		{docformat.PolicyName, envvar.Policy},
		{"config(Envoy 설정 생성)", envvar.Config},
		{docformat.ConsentName, envvar.Consent},
	} {
		for _, v := range list.vars {
			def := "없음"
			if v.Default != "" {
				def = code(v.Default)
			}
			rows = append(rows, []string{code(v.Name), list.reader, def, v.Effect})
		}
	}
	return rows
}

// composeRef는 Compose 파일의 변수 참조(${NAME, ${NAME:-, ${NAME:? 등)다.
var composeRef = regexp.MustCompile(`\$\{(\w+)(:\?)?`)

// Dotenv는 deploy/env.example의 변수 표다. 설명은 변수 바로 위의 주석 줄, 기본값은 env.example의 값이고,
// deploy/compose.yaml이 ${NAME:?로 참조하는 변수를 필수로 표시한다.
// 설명 주석이 없는 변수, Compose 파일이 참조하지 않는 변수, Compose 파일이 참조하지만 env.example에 없는 변수가 있으면 오류를 반환한다.
// 지원하지 않는 변수(envvar.Removed)는 Compose 파일이 참조해도 표에 넣지 않는다.
func Dotenv(root fs.FS) ([][]string, error) {
	example, err := fs.ReadFile(root, "deploy/env.example")
	if err != nil {
		return nil, err
	}
	compose, err := fs.ReadFile(root, "deploy/compose.yaml")
	if err != nil {
		return nil, err
	}
	required := map[string]bool{}
	for _, m := range composeRef.FindAllStringSubmatch(string(compose), -1) {
		required[m[1]] = required[m[1]] || m[2] != ""
	}
	for _, v := range envvar.Removed {
		delete(required, v.Name)
	}
	rows := [][]string{{"변수", "필수", "기본값", "설명"}}
	listed := map[string]bool{}
	comment := ""
	for line := range strings.Lines(string(example)) {
		line = strings.TrimRight(line, "\r\n")
		if text, ok := strings.CutPrefix(line, "#"); ok {
			comment = strings.TrimSpace(text)
			continue
		}
		if line == "" {
			comment = ""
			continue
		}
		name, row, err := dotenvRow(line, comment, required)
		if err != nil {
			return nil, err
		}
		listed[name] = true
		rows = append(rows, row)
		comment = ""
	}
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(required)) {
		if !listed[name] {
			errs = append(errs, fmt.Errorf("deploy/compose.yaml이 참조하는 %s가 deploy/env.example에 없음", name))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return rows, nil
}

// dotenvRow는 env.example의 "NAME=값" 줄과 그 바로 위 주석 comment로 만든 표의 행과 변수 이름이다.
func dotenvRow(line, comment string, required map[string]bool) (string, []string, error) {
	name, value, ok := strings.Cut(line, "=")
	if !ok {
		return "", nil, fmt.Errorf("deploy/env.example의 %q 줄이 NAME=값 꼴이 아님", line)
	}
	if comment == "" {
		return "", nil, fmt.Errorf("deploy/env.example의 %s 바로 위에 설명 주석이 없음", name)
	}
	req, referenced := required[name]
	if !referenced {
		return "", nil, fmt.Errorf("deploy/env.example의 %s를 deploy/compose.yaml이 참조하지 않음", name)
	}
	mark := "아니요"
	if req {
		mark = "예"
	}
	def := "없음"
	if value != "" {
		def = code(value)
	}
	return name, []string{code(name), mark, def, comment}, nil
}
