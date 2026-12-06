package settings

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/onprem-hipster-timer/auth/cmd/docgen/internal/docformat"
	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/hydraconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/operatorenv"
	"github.com/onprem-hipster-timer/auth/internal/consent"
)

// FixedSettings는 config가 Kratos, Hydra 추가 설정으로 정하는 설정 키와 값, deploy/compose.yaml이 environment로 정하는 변수를
// 서비스마다 표로 적은 것이다. 운영자 설정 파일 검사(operatorenv.Check)가 쓰는 것과 같은 값으로 만든다. 추가 설정은 훅 주소 없이
// 기본 게스트 schema id로 만들며, 목록은 내용 대신 설명을 적는다.
func FixedSettings() (string, error) {
	kratos, err := kratosconfig.Render(kratosconfig.Hooks{SchemaID: envvar.GuestSchemaID.Default})
	if err != nil {
		return "", err
	}
	hydra, err := hydraconfig.Render(consent.ClaimNames, clientconfig.Default().ResourceScopes())
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for i, s := range []struct {
		marker, file string
		config       []byte
		managed      []string
	}{
		{"kratos", "kratos.env", kratos, kratosconfig.ComposeEnvironment},
		{"hydra", "hydra.env", hydra, hydraconfig.ComposeEnvironment},
	} {
		section, err := fixedSection(s.config)
		if err != nil {
			return "", err
		}
		if i > 0 {
			b.WriteString("\n")
		}
		managed := make([]string, 0, len(s.managed))
		for _, name := range s.managed {
			managed = append(managed, code(name))
		}
		b.WriteString("<!-- fixed-settings:" + s.marker + ":start -->\n\n" + section +
			"\nauth가 정하는 변수(" + code(s.file) + "에 쓸 수 없음): " + strings.Join(managed, ", ") + "\n" +
			"\n<!-- fixed-settings:" + s.marker + ":end -->\n")
	}
	section, err := secondFactorSection()
	if err != nil {
		return "", err
	}
	b.WriteString("\n<!-- fixed-settings:kratos-second-factor:start -->\n\n" + section +
		"\n<!-- fixed-settings:kratos-second-factor:end -->\n")
	return b.String(), nil
}

// secondFactorSection은 SECOND_FACTOR_ENABLED를 켜면 config가 Kratos 추가 설정에 더하는 설정 키와 값의 표다.
func secondFactorSection() (string, error) {
	off, err := kratosconfig.Render(kratosconfig.Hooks{SchemaID: envvar.GuestSchemaID.Default})
	if err != nil {
		return "", err
	}
	on, err := kratosconfig.Render(kratosconfig.Hooks{SchemaID: envvar.GuestSchemaID.Default, SecondFactor: true})
	if err != nil {
		return "", err
	}
	offKeys, err := operatorenv.Keys(off)
	if err != nil {
		return "", err
	}
	var added map[string]any
	if err := json.Unmarshal(on, &added); err != nil {
		return "", err
	}
	for _, key := range offKeys {
		removePath(added, key)
	}
	out, err := json.Marshal(added)
	if err != nil {
		return "", err
	}
	return fixedSection(out)
}

// removePath는 config에서 점으로 구분한 key 자리의 값을 지우고, 비게 된 상위 객체도 지운다.
func removePath(config map[string]any, key string) {
	head, rest, nested := strings.Cut(key, ".")
	if !nested {
		delete(config, head)
		return
	}
	child, ok := config[head].(map[string]any)
	if !ok {
		return
	}
	removePath(child, rest)
	if len(child) == 0 {
		delete(config, head)
	}
}

// fixedSection은 추가 설정 config의 설정 키와 값을 적은 표다.
func fixedSection(config []byte) (string, error) {
	keys, err := operatorenv.Keys(config)
	if err != nil {
		return "", err
	}
	var root map[string]any
	if err := json.Unmarshal(config, &root); err != nil {
		return "", err
	}
	rows := [][]string{{"설정 키", "값"}}
	for _, key := range keys {
		node := any(root)
		for _, part := range strings.Split(key, ".") {
			node = node.(map[string]any)[part]
		}
		rows = append(rows, []string{code(key), fixedValue(node)})
	}
	return docformat.Table(rows), nil
}

// fixedValue는 표에 적는 설정 값이다. 목록은 내용 대신 설명을 적는다.
func fixedValue(v any) string {
	switch v := v.(type) {
	case string:
		if v == "" {
			return "빈 값"
		}
		return code(v)
	case float64:
		return code(strconv.FormatFloat(v, 'f', -1, 64))
	case bool:
		return code(strconv.FormatBool(v))
	case []any:
		if len(v) == 0 {
			return "빈 목록"
		}
		return "config가 만드는 목록"
	}
	return "config가 만드는 값"
}
