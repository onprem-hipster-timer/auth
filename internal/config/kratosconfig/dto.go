package kratosconfig

// Hooks는 Kratos가 애플리케이션을 호출하는 web hook 설정이다. URL이 비어 있으면 훅을 설정하지 않는다.
type Hooks struct {
	// URL은 훅 주소의 기준이다. 경로 HookPaths를 붙여 호출한다
	URL string
	// Authorization은 훅 요청의 Authorization 헤더 값이다. Kratos는 로그에 이 헤더의 값을 남기지 않는다
	Authorization string
	// SchemaID는 게스트 identity schema id다. 이 schema의 identity에 대해서만 호출한다
	SchemaID string
}
