package main

import (
	"encoding/base64"
	"encoding/json/v2"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
)

// exampleHooks는 예시 Kratos 추가 설정에 쓰는 훅 설정이다.
var exampleHooks = kratosconfig.Hooks{
	URL: "https://app.example.com/kratos-hooks", Authorization: "(KRATOS_HOOK_AUTHORIZATION)", SchemaID: "guest",
}

const base64Prefix = "base64://"

// kratosExtra는 예시 값으로 만든 Kratos 추가 설정(JSON)과, 그 안에 base64로 들어간 Jsonnet을 풀어 쓴 코드 블록을 하나씩 접힌
// 상자에 담은 것이다. JSON의 base64 값은 Jsonnet 상자의 번호로 바꿔 적는다. Jsonnet 상자의 제목에는 그 Jsonnet을 쓰는 첫 키 경로를,
// 본문 첫 줄에는 나머지 키 경로를 적는다.
func kratosExtra() (string, error) {
	out, err := kratosconfig.Render(exampleHooks)
	if err != nil {
		return "", err
	}
	var config any
	if err := json.Unmarshal(out, &config); err != nil {
		return "", err
	}
	var encoded []string
	keys := map[string][]string{}
	walkBase64(config, "", func(key, value string) {
		if _, ok := keys[value]; !ok {
			encoded = append(encoded, value)
		}
		keys[value] = append(keys[value], key)
	})
	text := string(out)
	var b strings.Builder
	for i, value := range encoded {
		n := strconv.Itoa(i + 1)
		text = strings.ReplaceAll(text, `"`+value+`"`, `"`+base64Prefix+"<Jsonnet "+n+`>"`)
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, base64Prefix))
		if err != nil {
			return "", err
		}
		var others []string
		for _, k := range keys[value][1:] {
			others = append(others, code(k))
		}
		b.WriteString("\n" + collapsed("Jsonnet "+n+"("+keys[value][0]+")", others, "jsonnet", string(decoded)))
	}
	return collapsed("Kratos 추가 설정(JSON)", nil, "json", text) + b.String(), nil
}

// collapsed는 title을 제목으로 단 접힌 note 상자에 language 코드 블록 content를 담은 것이다. others가 있으면 코드 블록 앞에
// 이 Jsonnet을 함께 쓰는 위치로 적는다.
func collapsed(title string, others []string, language, content string) string {
	body := ""
	if len(others) > 0 {
		body = "이 Jsonnet을 함께 쓰는 위치 " + strings.Join(others, ", ") + "\n\n"
	}
	body += "```" + language + "\n" + strings.TrimSuffix(content, "\n") + "\n```"
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = "    " + line
		}
	}
	return `??? note "` + strings.ReplaceAll(title, `"`, "&quot;") + "\"\n\n" + strings.Join(lines, "\n") + "\n"
}

// walkBase64는 v 안의 base64Prefix로 시작하는 문자열마다 키 경로와 값으로 f를 부른다. 객체의 키는 정렬한 순서로 돈다.
func walkBase64(v any, key string, f func(key, value string)) {
	switch v := v.(type) {
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(v)) {
			next := k
			if key != "" {
				next = key + "." + k
			}
			walkBase64(v[k], next, f)
		}
	case []any:
		for i, item := range v {
			walkBase64(item, key+"["+strconv.Itoa(i)+"]", f)
		}
	case string:
		if strings.HasPrefix(v, base64Prefix) {
			f(key, v)
		}
	}
}
