package checks

import (
	"strings"

	"github.com/onprem-hipster-timer/auth/cmd/docgen/internal/docformat"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// SubmitPaths는 셀프서비스 제출 경로와 그 method 표다.
func SubmitPaths() [][]string {
	return [][]string{
		{"플로우", "Kratos 경로"},
		{"로그인", code(layout.LoginSubmitPath)},
		{"회원 가입", code(layout.RegistrationSubmitPath)},
		{"이메일 인증", code(layout.VerificationSubmitPath)},
		{"계정 복구", code(layout.RecoverySubmitPath)},
		{"설정 변경", code(layout.SettingsSubmitPath)},
	}
}

// submitFlows는 제출 경로와 문서의 플로우 이름, submit-fields.md의 구역 표시 이름이다.
var submitFlows = []struct{ path, name, marker string }{
	{layout.LoginSubmitPath, "로그인", "login"},
	{layout.RegistrationSubmitPath, "회원 가입", "registration"},
	{layout.SettingsSubmitPath, "설정 변경", "settings"},
	{layout.VerificationSubmitPath, "이메일 인증", "verification"},
	{layout.RecoverySubmitPath, "계정 복구", "recovery"},
}

// SubmitFields는 플로우마다 method와 그 method가 받는 최상위 필드(policy.SubmitMethods)의 표다. 표마다
// <!-- submit-fields:<구역>:start -->와 end 표시로 감싸 따로 포함할 수 있다. 문자열이 아닌 필드는 형식을 붙인다.
func SubmitFields() string {
	var b strings.Builder
	for i, flow := range submitFlows {
		if i > 0 {
			b.WriteString("\n")
		}
		rows := [][]string{{"method", "필드"}}
		for _, m := range policy.SubmitMethods(flow.path) {
			fields := make([]string, 0, len(m.Fields))
			for _, f := range m.Fields {
				field := code(f.Name)
				if f.Kind != "문자열" {
					field += "(" + f.Kind + ")"
				}
				fields = append(fields, field)
			}
			rows = append(rows, []string{code(m.Method), strings.Join(fields, ", ")})
		}
		b.WriteString("<!-- " + flow.name + " " + flow.path + " -->\n")
		b.WriteString("<!-- submit-fields:" + flow.marker + ":start -->\n\n")
		b.WriteString(docformat.Table(rows))
		b.WriteString("\n<!-- submit-fields:" + flow.marker + ":end -->\n")
	}
	return b.String()
}
