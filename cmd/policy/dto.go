package main

// environmentPaths는 policy config가 Kratos, Hydra 환경 파일을 쓸 경로다. 빈 경로의 파일은 쓰지 않는다.
type environmentPaths struct {
	kratos, hydra string
}
