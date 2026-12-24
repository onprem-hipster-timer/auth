// Package screenstest는 예시 화면(examples/screens)이 보내는 요청이 이 저장소의 경로, 제출 필드, 오류 id와 맞는지 확인한다.
// 화면의 스크립트를 실행하지 않고 소스 문자열을 읽는다.
package screenstest

import (
	"net/http"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/apierror"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/consent"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

func TestSubmitBodiesUseAcceptedFields(t *testing.T) {
	pages := map[string]string{
		"login.js":        layout.LoginSubmitPath,
		"registration.js": layout.RegistrationSubmitPath,
		"verification.js": layout.VerificationSubmitPath,
		"recovery.js":     layout.RecoverySubmitPath,
		"settings.js":     layout.SettingsSubmitPath,
	}
	for page, path := range pages {
		t.Run(page, func(t *testing.T) {
			src := readScreen(t, page)
			methods := methodValue.FindAllStringSubmatch(src, -1)
			require.Len(t, methods, 1, "제출하는 method는 하나다")
			idx := slices.IndexFunc(policy.SubmitMethods(path), func(m policy.SubmitMethod) bool { return m.Method == methods[0][1] })
			require.NotEqual(t, -1, idx, "%s가 받지 않는 method: %s", path, methods[0][1])
			var accepted []string
			for _, f := range policy.SubmitMethods(path)[idx].Fields {
				accepted = append(accepted, f.Name)
			}
			calls := submitKeys(src)
			require.NotEmpty(t, calls)
			for _, keys := range calls {
				for _, key := range append(keys, "csrf_token") {
					assert.Contains(t, accepted, key, "%s method=%s", path, methods[0][1])
				}
			}
		})
	}
}

func TestSubmitSendsCSRFToken(t *testing.T) {
	assert.Contains(t, readScreen(t, "auth.js"), "csrf_token: csrf.attributes.value", "submit이 csrf_token을 넣지 않는다")
}

func TestFlowAddresses(t *testing.T) {
	auth := readScreen(t, "auth.js")
	prefix := "`${AUTH_URL}" + strings.TrimSuffix(layout.IdentityPrefix, "/") + "/self-service`"
	assert.Contains(t, auth, prefix, "auth.js에 %s가 없다", prefix)
	paths := []string{
		layout.LoginSubmitPath, layout.RegistrationSubmitPath, layout.VerificationSubmitPath,
		layout.RecoverySubmitPath, layout.SettingsSubmitPath,
	}
	names := regexp.MustCompile(`\b(?:loadFlow|getFlow)\("([a-z]+)"`)
	files, err := filepath.Glob(filepath.Join(screensDir, "*.js"))
	require.NoError(t, err)
	found := 0
	for _, file := range files {
		for _, m := range names.FindAllStringSubmatch(readScreen(t, filepath.Base(file)), -1) {
			assert.Contains(t, paths, "/self-service/"+m[1], file)
			found++
		}
	}
	assert.Positive(t, found)
}

func TestConsentRequests(t *testing.T) {
	src := readScreen(t, "consent.js")
	for _, want := range []string{
		"`${AUTH_URL}" + layout.ConsentPath + "/request?consent_challenge=",
		"`${AUTH_URL}" + layout.ConsentPath + "`, { method: \"POST\"",
		"`${AUTH_URL}" + layout.LogoutPath + "/request?logout_challenge=",
		"`${AUTH_URL}" + layout.LogoutPath + "`, { method: \"POST\"",
	} {
		assert.Contains(t, src, want, "consent.js에 %s가 없다", want)
	}
	tags := jsonTags(reflect.TypeFor[consent.Description]())
	read := regexp.MustCompile(`res\.body\.([a-z_]+)`).FindAllStringSubmatch(src, -1)
	for _, m := range read {
		if m[1] != "redirect_to" {
			assert.Contains(t, tags, m[1])
		}
	}
	metadata := jsonTags(reflect.TypeFor[consent.MetadataClient]())
	for _, m := range regexp.MustCompile(`\bmeta\.([a-z_]+)`).FindAllStringSubmatch(src, -1) {
		assert.Contains(t, metadata, m[1], "consent.js가 읽는 client_id_metadata의 %s가 없다", m[1])
	}
}

func TestLogoutReadsDescription(t *testing.T) {
	_, logout, found := strings.Cut(readScreen(t, "consent.js"), "async function startLogout()")
	require.True(t, found, "consent.js에 startLogout이 없다")
	logout, _, _ = strings.Cut(logout, "\n}\n")
	tags := jsonTags(reflect.TypeFor[consent.LogoutDescription]())
	read := regexp.MustCompile(`res\.body\.([a-z_]+)`).FindAllStringSubmatch(logout, -1)
	require.NotEmpty(t, read)
	for _, m := range read {
		assert.Contains(t, tags, m[1], "consent.js가 읽는 로그아웃 요청의 %s가 없다", m[1])
	}
}

// jsonTags는 구조체 typ의 필드(구조체에 넣은 구조체의 필드 포함)마다 JSON 이름이다.
func jsonTags(typ reflect.Type) []string {
	var tags []string
	for _, field := range reflect.VisibleFields(typ) {
		tag, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		tags = append(tags, tag)
	}
	return tags
}

func TestRefusalsHaveText(t *testing.T) {
	auth := readScreen(t, "auth.js")
	for _, e := range []apierror.Error{
		apierror.InvalidIdentifier, apierror.AddressNotAccepted, apierror.SettingsRequireEmailRecovery,
		apierror.ConsentForbidden, apierror.InvalidConsentChallenge(http.StatusNotFound),
		apierror.InvalidLogoutChallenge(http.StatusNotFound),
	} {
		assert.Contains(t, auth, "\n  "+e.ID+": ", "auth.js의 ERRORS에 %s의 문구가 없다", e.ID)
	}
}

func TestCSPAllowsAuthURL(t *testing.T) {
	m := regexp.MustCompile(`export const AUTH_URL = "([^"]+)";`).FindStringSubmatch(readScreen(t, "config.js"))
	require.Len(t, m, 2)
	pages, err := filepath.Glob(filepath.Join(screensDir, "*.html"))
	require.NoError(t, err)
	require.NotEmpty(t, pages)
	for _, page := range pages {
		assert.Contains(t, readScreen(t, filepath.Base(page)), "connect-src "+m[1]+";", page)
	}
}
