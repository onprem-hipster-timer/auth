package consent

import "net/url"

// withChallenge는 address의 쿼리 문자열에 이름이 param인 challenge를 더한 주소다.
func withChallenge(address, param, challenge string) (string, error) {
	u, err := url.Parse(address)
	if err != nil {
		return "", err
	}
	query := u.Query()
	query.Set(param, challenge)
	u.RawQuery = query.Encode()
	return u.String(), nil
}
