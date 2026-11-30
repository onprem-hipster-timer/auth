package operatorenv

// Rules는 운영자 설정 파일 하나에 적용하는 규칙이다. 설정 키는 점으로 구분한 Kratos, Hydra 설정 키다.
type Rules struct {
	// Fixed는 config가 추가 설정으로 정하는 설정 키다
	Fixed []string
	// Managed는 deploy/compose.yaml이 그 서비스의 environment로 넣는 변수 이름이다
	Managed []string
	// Together는 함께, 같은 값으로 설정해야 하는 설정 키의 짝이다
	Together [][2]string
}
