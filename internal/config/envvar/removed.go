package envvar

import "errors"

// Removed는 지원하지 않는 환경 변수다. config는 이 변수에 값이 있으면 실행되지 않는다. Effect는 실행되지 않을 때의 안내다.
var Removed = []Var{
	{
		Name:   "KRATOS_HOOK_AUTHORIZATION",
		Effect: "훅 요청의 Authorization 헤더는 auth가 발급한 액세스 토큰이다. 이 변수를 지우고 애플리케이션이 토큰을 검증하게 한다",
	},
}

// CheckRemoved는 Removed의 변수에 값이 있으면 그 이름과 안내를 적은 오류를 반환한다. 오류에는 값을 넣지 않는다.
func CheckRemoved() error {
	var errs []error
	for _, v := range Removed {
		if v.Value() != "" {
			errs = append(errs, errors.New(v.Name+"는 지원하지 않는 변수임: "+v.Effect))
		}
	}
	return errors.Join(errs...)
}
