package settings

import (
	"strings"

	"github.com/onprem-hipster-timer/auth/cmd/docgen/internal/docformat"
	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
)

// HookPoints는 Kratos가 플로우 뒤에 훅을 실행하는 시점마다 config가 두는 훅과 결정(kratosconfig.HookPoints)의 표다.
// <!-- hook-points:start -->와 end 표시로 감싼다.
func HookPoints(points []kratosconfig.HookPoint) string {
	rows := [][]string{{"플로우", "method", "훅", "결정"}}
	for _, p := range points {
		method := code(p.Method)
		if p.Method == kratosconfig.FlowWide {
			method = "모든 method(" + code("after.hooks") + ")"
		}
		hooks, decision := "-", "config가 정하지 않음"
		if p.Managed {
			hooks, decision = hookNames(p), "config가 정함"
		}
		rows = append(rows, []string{code(p.Flow), method, hooks, decision})
	}
	return "<!-- hook-points:start -->\n\n" + docformat.Table(rows) + "\n<!-- hook-points:end -->\n"
}

// hookNames는 p가 차례로 두는 훅이다. web hook에는 경로와, 훅 주소가 있을 때만 둔다는 것을 적는다.
func hookNames(p kratosconfig.HookPoint) string {
	var names []string
	if p.WebHook != nil {
		names = append(names, code("web_hook")+"("+code(p.WebHook.Path)+", 훅 주소가 있을 때)")
	}
	for _, h := range p.Hooks {
		names = append(names, code(h))
	}
	if len(names) == 0 {
		return "빈 목록"
	}
	return strings.Join(names, ", ")
}
