package main

// goPackage는 모듈 안 패키지 하나와 그 패키지가 import하는 모듈 안 패키지다. 경로는 모듈 루트 기준이고, 테스트 파일의 import는
// 담지 않는다.
type goPackage struct {
	Path    string
	Imports []string
}
