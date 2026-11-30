package policy

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode/utf8"

	"github.com/onprem-hipster-timer/auth/internal/config/layout"
)

// identifierRefused는 제출의 식별자가 ASCII 밖의 문자를 담은 문자열인지 답한다. 식별자가 없거나 둘 이상이거나 문자열이 아니면
// 거절하지 않는다.
func identifierRefused(submitPath string, sub *submission) bool {
	found, _ := submittedIdentifiers(submitPath, sub)
	if len(found) != 1 {
		return false
	}
	identifier, isString := found[0].(string)
	return isString && !isASCII(identifier)
}

// 로그인 식별자의 필드 (password_identifier는 이전 이름).
var loginIdentifierFields = []string{"identifier", "password_identifier"}

// submittedIdentifiers는 제출에서 식별자 자리에 있는 값들이다. 식별자를 받는 제출 경로가 아니면 ok가 false다.
// 식별자는 로그인은 identifier·password_identifier, 가입은 traits.email, 인증·복구는 email이다.
func submittedIdentifiers(submitPath string, sub *submission) (found []any, ok bool) {
	switch submitPath {
	case layout.LoginSubmitPath:
		for _, field := range loginIdentifierFields {
			found = append(found, sub.values(field)...)
		}
		return found, true
	case layout.RegistrationSubmitPath:
		return sub.values(traitsField, emailField), true
	case layout.VerificationSubmitPath, layout.RecoverySubmitPath:
		return sub.values(emailField), true
	}
	return nil, false
}

// identifierKey는 같은 IP·제출 경로·식별자로 세는 한도의 키다. 식별자가 없거나 null이면 세지 않는다(ok가 false).
// 문자열 식별자는 normalizeIdentifier로 맞추고, 둘 이상인 식별자와 문자열이 아닌 식별자는 IP·경로마다 한 칸으로 센다.
// 키에는 식별자 대신 SHA-256 해시를 둔다.
func identifierKey(r *request) (string, bool) {
	found, ok := submittedIdentifiers(r.submitPath, r.submission)
	if !ok || len(found) == 0 || len(found) == 1 && found[0] == nil {
		return "", false
	}
	normalized := ""
	if identifier, isString := found[0].(string); len(found) == 1 && isString {
		normalized = normalizeIdentifier(identifier)
	}
	digest := sha256.Sum256([]byte(r.submitPath + "\n" + normalized))
	return r.method + " " + r.clientIP + " identifier " + hex.EncodeToString(digest[:]), true
}

// normalizeIdentifier는 Kratos가 같은 식별자로 찾는 표기를 같은 값으로 맞춘다. Kratos는 식별자를
// strings.ToLower(strings.TrimSpace(v))로 찾고, 식별자는 ASCII 문자만 받으므로(identifierRefused) 앞뒤의 ASCII 공백
// (\t \n \v \f \r, 스페이스)을 떼고 소문자로 바꾸면 같다.
func normalizeIdentifier(value string) string {
	return strings.ToLower(strings.Trim(value, " \t\n\v\f\r"))
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
