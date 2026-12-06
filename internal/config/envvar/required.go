package envvar

import "fmt"

// off는 켜고 끄는 변수의 기본값(끔)이다.
const off = "false"

// SecondFactorEnabled는 2단계 인증(TOTP, 복구 코드)을 켜는지다. policy 서비스와 Kratos 추가 설정 생성이 함께 읽는다.
var SecondFactorEnabled = Var{
	Name:    "SECOND_FACTOR_ENABLED",
	Default: off,
	Effect: "2단계 인증(TOTP, 복구 코드) 사용 여부. `true`, `false`, `1`, `0` 등을 지정한다. 켜면 Kratos의 TOTP와 복구 " +
		"코드(`lookup_secret`)를 켜고, 2단계 인증을 등록한 회원은 로그인할 때마다 2단계 인증을 거친다. `TURNSTILE_SECRET_KEY`가 " +
		"필요하다. `CLIENT_ID_METADATA_ENABLED`를 켜려면 이 값도 켜야 한다. 해석할 수 없는 값이면 실행되지 않는다",
}

// Flag는 v를 Bool로 읽는다. 읽을 수 없으면 변수 이름을 담은 오류를 반환한다.
func Flag(v Var) (bool, error) {
	enabled, err := v.Bool()
	if err != nil {
		return false, fmt.Errorf("%s를 읽을 수 없음: %w", v.Name, err)
	}
	return enabled, nil
}

// CheckRequired는 함께 켜야 하는 설정을 검사한다. 게스트 기능과 2단계 인증은 TURNSTILE_SECRET_KEY가, URL client_id는 2단계
// 인증이 필요하다. 각 값은 읽을 수 있다고 본다(읽을 수 없는 값은 읽는 쪽이 먼저 오류로 답한다).
func CheckRequired() error {
	for _, v := range []Var{GuestEnabled, SecondFactorEnabled} {
		if on, _ := v.Bool(); on && TurnstileSecretKey.Value() == "" {
			return fmt.Errorf("%s=true에는 %s 값이 필요함", v.Name, TurnstileSecretKey.Name)
		}
	}
	secondFactor, _ := SecondFactorEnabled.Bool()
	if clientIDs, _ := ClientIDMetadataEnabled.Bool(); clientIDs && !secondFactor {
		return fmt.Errorf("%s=true에는 %s=true가 필요함", ClientIDMetadataEnabled.Name, SecondFactorEnabled.Name)
	}
	return nil
}
