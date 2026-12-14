package kratosconfig

// Hooks는 Kratos가 애플리케이션을 호출하는 web hook 설정이다.
type Hooks struct {
	// Enabled가 true이면 HookPoints의 WebHook을 Envoy 훅 리스너(HookListenerURL)로 보낸다. Envoy가 애플리케이션으로 전달한다
	Enabled bool
	// SchemaID는 게스트 identity schema id다. 이 schema의 identity에 대해서만 호출한다
	SchemaID string
	// SecondFactor가 true이면 2단계 인증(TOTP, 복구 코드)을 켠다(SECOND_FACTOR_ENABLED)
	SecondFactor bool
}

// WebHook은 애플리케이션을 부르는 web hook 하나다.
type WebHook struct {
	// Path는 HookListenerURL 뒤에 붙이는 경로다. Envoy가 같은 경로를 애플리케이션 훅 주소의 기준 뒤에 붙여 전달한다
	Path string
	// Body는 요청 본문 Jsonnet이다. %s 자리에 게스트 schema id(JSON 문자열)를 넣는다
	Body string
}
