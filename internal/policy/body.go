package policy

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/policy/internal/submission"
)

// identifierRefused는 제출의 식별자가 ASCII 밖의 문자를 담은 문자열인지 답한다. 식별자가 없거나 둘 이상이거나 문자열이 아니면
// 거절하지 않는다.
func identifierRefused(submitPath string, sub *submission.Submission) bool {
	found, _ := submittedIdentifiers(submitPath, sub)
	if len(found) != 1 {
		return false
	}
	identifier, isString := found[0].(string)
	return isString && !isASCII(identifier)
}

// submittedIdentifiers는 제출에서 식별자 자리에 있는 값들이다. 식별자를 받는 제출 경로가 아니면 ok가 false다.
// 식별자는 로그인은 identifier·password_identifier, 가입은 traits.email, 인증·복구는 email이다.
func submittedIdentifiers(submitPath string, sub *submission.Submission) (found []any, ok bool) {
	switch submitPath {
	case layout.LoginSubmitPath:
		return sub.LoginIdentifiers(), true
	case layout.RegistrationSubmitPath:
		return sub.TraitsEmail(), true
	case layout.VerificationSubmitPath, layout.RecoverySubmitPath:
		return sub.Email(), true
	}
	return nil, false
}

// identifierKey는 Envoy가 식별자별 요청 제한에서 세는 키다. 메서드, 제출 경로, 식별자가 같은 제출은 클라이언트 주소와 상관없이
// 같은 키다. 식별자가 없거나 null이면 세지 않는다(ok가 false). 문자열 식별자는 normalizeIdentifier로 맞추고, 둘 이상인 식별자와
// 문자열이 아닌 식별자는 경로마다 한 칸으로 센다. 식별자가 Envoy의 메타데이터, 로그, 통계에 남지 않도록 키는 SHA-256 해시다.
func identifierKey(r *request) (string, bool) {
	found, ok := submittedIdentifiers(r.submitPath, r.submission)
	if !ok || len(found) == 0 || len(found) == 1 && found[0] == nil {
		return "", false
	}
	normalized := ""
	if identifier, isString := found[0].(string); len(found) == 1 && isString {
		normalized = normalizeIdentifier(identifier)
	}
	digest := sha256.Sum256([]byte(r.method + "\n" + r.submitPath + "\n" + normalized))
	return hex.EncodeToString(digest[:]), true
}

// normalizeIdentifier는 Kratos가 비밀번호·코드 식별자를 찾을 때와 같이 맞춘다(Kratos의 strings.ToLower(strings.TrimSpace(v))).
func normalizeIdentifier(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// 식별자별 요청 제한이 세는 메서드.
var submitMethods = map[string]bool{
	http.MethodPost:   true,
	http.MethodPut:    true,
	http.MethodPatch:  true,
	http.MethodDelete: true,
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
