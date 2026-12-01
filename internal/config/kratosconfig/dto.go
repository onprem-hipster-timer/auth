package kratosconfig

// Hooks는 Kratos가 애플리케이션을 호출하는 web hook 설정이다. URL이 비어 있으면 훅을 설정하지 않는다.
type Hooks struct {
	// URL은 훅 주소의 기준이다. HookPoints의 WebHook.Path를 붙여 호출한다
	URL string
	// Authorization은 훅 요청의 Authorization 헤더 값이다. Kratos는 로그에 이 헤더의 값을 남기지 않는다
	Authorization string
	// SchemaID는 게스트 identity schema id다. 이 schema의 identity에 대해서만 호출한다
	SchemaID string
}

// WebHook은 애플리케이션을 부르는 web hook 하나다.
type WebHook struct {
	// Path는 Hooks.URL 뒤에 붙이는 경로다
	Path string
	// Body는 요청 본문 Jsonnet이다. %s 자리에 게스트 schema id(JSON 문자열)를 넣는다
	Body string
}
