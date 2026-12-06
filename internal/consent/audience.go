package consent

// invalidTarget은 클라이언트에 등록되지 않은 resource가 있거나 resource가 있어야 하는데 없는 인가 요청을 거부할 때 Hydra에
// 보내는 OAuth 2.0 오류다(RFC 8707 2절).
var invalidTarget = map[string]any{
	"error":             "invalid_target",
	"error_description": "The requested resource is invalid, missing, unknown, or malformed.",
}
