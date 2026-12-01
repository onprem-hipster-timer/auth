package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

// submitFlows는 플로우마다 policy 서비스의 제출 경로가 받는 method(Kratos 명세)다.
func submitFlows() map[string][]string {
	flows := map[string][]string{}
	for flow, path := range map[string]string{
		"login": layout.LoginSubmitPath, "registration": layout.RegistrationSubmitPath, "settings": layout.SettingsSubmitPath,
	} {
		flows[flow] = []string{}
		for _, m := range policy.SubmitMethods(path) {
			flows[flow] = append(flows[flow], m.Method)
		}
	}
	return flows
}

func TestHookPointsCoverSubmitMethods(t *testing.T) {
	t.Run("login, registration, settings 제출 경로가 받는 method는 모두 kratosconfig.HookPoints에 행이 있다", func(t *testing.T) {
		flows := submitFlows()
		require.NotEmpty(t, flows["login"])
		assert.Empty(t, kratosconfig.Undecided(kratosconfig.HookPoints, flows))
	})
}
