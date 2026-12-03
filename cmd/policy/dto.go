package main

// environmentPaths는 policy config가 Kratos, Hydra 환경 파일을 쓸 경로와 훅 클라이언트 파일을 쓸 디렉터리다. 빈 경로의 파일은 쓰지
// 않는다.
type environmentPaths struct {
	kratos, hydra, hookClient string
}

// hookClientFile은 훅 클라이언트 파일 name의 경로다. 디렉터리가 없으면 빈 경로다.
func (p environmentPaths) hookClientFile(name string) string {
	if p.hookClient == "" {
		return ""
	}
	return p.hookClient + "/" + name
}
