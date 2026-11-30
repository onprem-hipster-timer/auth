package repocheck

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
)

// moduleRoot는 현재 디렉터리에서 위로 올라가며 처음 만나는 go.mod의 디렉터리다.
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod를 찾지 못함")
		}
		dir = parent
	}
}

func TestRepositoryLayout(t *testing.T) {
	t.Run("모듈의 모든 테스트 파일이 배치 규칙을 지킨다", func(t *testing.T) {
		found, err := check(os.DirFS(moduleRoot(t)))
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range found {
			t.Error(v)
		}
	})
}

// finding은 위반 하나의 파일, 테스트 함수, 규칙이다.
type finding struct{ file, fn, rule string }

// assertViolations는 fsys를 검사한 결과의 파일, 테스트 함수, 규칙이 want와 같은지 본다.
func assertViolations(t *testing.T, fsys fstest.MapFS, want ...finding) {
	t.Helper()
	found, err := check(fsys)
	if err != nil {
		t.Fatal(err)
	}
	got := []finding{}
	for _, v := range found {
		got = append(got, finding{v.File, v.Func, v.Rule})
		if v.Message == "" {
			t.Errorf("%s: 메시지가 비었음", v.File)
		}
	}
	if want == nil {
		want = []finding{}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("위반 %v, 기대 %v", found, want)
	}
}

func file(src string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(src)} }

// testFile은 package counter인 테스트 파일이다.
func testFile(body string) *fstest.MapFile {
	return file("package counter\n\nimport \"testing\"\n\n" + body)
}

// counterSource는 공개 함수와 비공개 이름(함수, 상수, 필드, 메서드)을 함께 선언한 소스다.
const counterSource = `package counter

type Counter struct{ n int }

func New() *Counter { return &Counter{} }

func (c *Counter) Add() { c.n += step }

func (c *Counter) reset() { c.n = 0 }

const step = 1

func double(x int) int { return 2 * x }
`

func TestCheckCompliant(t *testing.T) {
	t.Run("소스 옆에는 비공개 이름을 쓰는 같은 이름의 테스트, 테스트 전용 디렉터리에는 공개 API 테스트를 두면 위반이 없다", func(t *testing.T) {
		assertViolations(t, fstest.MapFS{
			"go.mod":                  file("module example.com/m\n"),
			"counter/counter.go":      file(counterSource),
			"counter/counter_test.go": testFile("func TestDouble(t *testing.T) { _ = double(2) }\n"),
			"counter/countertest/a_test.go": file("package countertest\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/counter\"\n)\n\n" +
				"func TestAdd(t *testing.T) { counter.New().Add() }\n"),
		})
	})
	for name, use := range map[string]string{
		"비공개 상수":  "_ = step",
		"비공개 필드":  "_ = New().n",
		"비공개 메서드": "New().reset()",
		"비공개 필드를 구조체 리터럴 키로": "_ = Counter{n: 1}",
	} {
		t.Run(name+"만 쓰는 같은 패키지 테스트도 소스 옆에 둘 수 있다", func(t *testing.T) {
			assertViolations(t, fstest.MapFS{
				"counter/counter.go":      file(counterSource),
				"counter/counter_test.go": testFile("func TestUse(t *testing.T) { " + use + " }\n"),
			})
		})
	}
	t.Run("소스가 없는 디렉터리의 테스트는 검사하지 않는다", func(t *testing.T) {
		assertViolations(t, fstest.MapFS{
			"suite/a_test.go": file("package suite\n"),
			"suite/b_test.go": file("package suite_test\n"),
			"suite/c_test.go": file("//go:build integration\n\npackage suite\n"),
		})
	})
}

func TestCheckFunctions(t *testing.T) {
	t.Run("공개 이름만 쓰는 테스트 함수는 테스트 전용 디렉터리로 옮기라고 한다", func(t *testing.T) {
		assertViolations(t, fstest.MapFS{
			"counter/counter.go":      file(counterSource),
			"counter/counter_test.go": testFile("func TestAdd(t *testing.T) { New().Add() }\n"),
		}, finding{"counter/counter_test.go", "TestAdd", ruleNoUnexported})
	})
	t.Run("비공개 이름을 쓰는 테스트 함수와 같은 파일에 있어도 공개 이름만 쓰는 테스트 함수는 위반이다", func(t *testing.T) {
		assertViolations(t, fstest.MapFS{
			"counter/counter.go": file(counterSource),
			"counter/counter_test.go": testFile("func TestDouble(t *testing.T) { _ = double(2) }\n\n" +
				"func TestAdd(t *testing.T) { New().Add() }\n\nfunc BenchmarkAdd(b *testing.B) { New().Add() }\n\n" +
				"func FuzzAdd(f *testing.F) { New().Add() }\n\nfunc ExampleNew() { New() }\n"),
		}, finding{"counter/counter_test.go", "TestAdd", ruleNoUnexported},
			finding{"counter/counter_test.go", "BenchmarkAdd", ruleNoUnexported},
			finding{"counter/counter_test.go", "FuzzAdd", ruleNoUnexported},
			finding{"counter/counter_test.go", "ExampleNew", ruleNoUnexported})
	})
	t.Run("소스의 비공개 이름과 같은 이름을 테스트에서 다시 선언해 쓰면 위반이다", func(t *testing.T) {
		assertViolations(t, fstest.MapFS{
			"counter/counter.go": file(counterSource),
			"counter/counter_test.go": testFile("type fake struct{ n int }\n\nfunc (fake) reset() {}\n\n" +
				"func TestUse(t *testing.T) { step := 2; f := fake{n: step}; f.reset(); _ = f.n }\n"),
		}, finding{"counter/counter_test.go", "TestUse", ruleNoUnexported})
	})
	t.Run("TestMain과 소문자로 이어지는 이름은 테스트 함수로 보지 않는다", func(t *testing.T) {
		assertViolations(t, fstest.MapFS{
			"counter/counter.go": file(counterSource),
			"counter/counter_test.go": testFile("func TestMain(m *testing.M) { New().Add() }\n\nfunc Testable() { New().Add() }\n\n" +
				"func TestDouble(t *testing.T) { _ = double(2) }\n"),
		})
	})
	t.Run("빌드 제약이 있는 테스트 파일도 검사한다", func(t *testing.T) {
		assertViolations(t, fstest.MapFS{
			"counter/counter.go":      file(counterSource),
			"counter/counter_test.go": file("//go:build integration\n\npackage counter\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) { New().Add() }\n"),
		}, finding{"counter/counter_test.go", "TestAdd", ruleNoUnexported})
	})
	t.Run("main 패키지의 테스트에도 같은 규칙을 적용한다", func(t *testing.T) {
		assertViolations(t, fstest.MapFS{
			"cmd/tool/main.go":      file("package main\n\nfunc main() {}\n\nfunc Run() {}\n"),
			"cmd/tool/main_test.go": file("package main\n\nimport \"testing\"\n\nfunc TestRun(t *testing.T) { Run() }\n"),
		}, finding{"cmd/tool/main_test.go", "TestRun", ruleNoUnexported})
	})
}

func TestCheckHelpers(t *testing.T) {
	t.Run("같은 디렉터리 테스트 파일의 도우미를 몇 단계 거쳐 비공개 이름에 닿아도 된다", func(t *testing.T) {
		assertViolations(t, fstest.MapFS{
			"counter/counter.go":      file(counterSource),
			"counter/counter_test.go": testFile("func TestUse(t *testing.T) { outer() }\n\nfunc outer() { var f fake; f.run() }\n"),
			"counter/double.go":       file("package counter\n"),
			"counter/double_test.go": testFile("type fake struct{}\n\nfunc (fake) run() { inner() }\n\nfunc inner() { _ = double(1) }\n\n" +
				"func TestInner(t *testing.T) { inner() }\n"),
		})
	})
	t.Run("공개 이름만 쓰는 도우미를 거치면 위반이다", func(t *testing.T) {
		assertViolations(t, fstest.MapFS{
			"counter/counter.go":      file(counterSource),
			"counter/counter_test.go": testFile("func TestUse(t *testing.T) { helper() }\n\nfunc helper() { New().Add() }\n"),
		}, finding{"counter/counter_test.go", "TestUse", ruleNoUnexported})
	})
	t.Run("서로 부르는 도우미가 비공개 이름에 닿지 않으면 멈추고 위반으로 알린다", func(t *testing.T) {
		assertViolations(t, fstest.MapFS{
			"counter/counter.go": file(counterSource),
			"counter/counter_test.go": testFile("func TestPing(t *testing.T) { ping(1) }\n\nfunc TestPong(t *testing.T) { pong(1) }\n\n" +
				"func ping(n int) { if n > 0 { pong(n - 1) } }\n\nfunc pong(n int) { if n > 0 { ping(n - 1) }; New().Add() }\n"),
		}, finding{"counter/counter_test.go", "TestPing", ruleNoUnexported},
			finding{"counter/counter_test.go", "TestPong", ruleNoUnexported})
	})
	t.Run("서로 부르는 도우미 중 하나가 비공개 이름에 닿으면 둘 다 닿는다", func(t *testing.T) {
		assertViolations(t, fstest.MapFS{
			"counter/counter.go": file(counterSource),
			"counter/counter_test.go": testFile("func TestPing(t *testing.T) { ping(1) }\n\nfunc TestPong(t *testing.T) { pong(1) }\n\n" +
				"func ping(n int) { if n > 0 { pong(n - 1) } }\n\nfunc pong(n int) { if n > 0 { ping(n - 1) }; _ = step }\n"),
		})
	})
}

func TestCheckFiles(t *testing.T) {
	t.Run("이름이 같은 소스 파일이 없는 같은 패키지 테스트는 위반이다", func(t *testing.T) {
		assertViolations(t, fstest.MapFS{
			"counter/counter.go":     file(counterSource),
			"counter/double_test.go": testFile("func TestDouble(t *testing.T) { _ = double(2) }\n"),
		}, finding{"counter/double_test.go", "", ruleUnpaired})
	})
	t.Run("테스트 함수가 없는 같은 패키지 테스트 파일은 위반이다", func(t *testing.T) {
		assertViolations(t, fstest.MapFS{
			"counter/counter.go":      file(counterSource),
			"counter/counter_test.go": file("package counter\n\nfunc helper() { _ = double(1) }\n"),
		}, finding{"counter/counter_test.go", "", ruleNoTests})
	})
	t.Run("짝이 없고 비공개 이름도 쓰지 않으면 두 규칙을 모두 알린다", func(t *testing.T) {
		assertViolations(t, fstest.MapFS{
			"counter/counter.go":  file(counterSource),
			"counter/add_test.go": testFile("func TestAdd(t *testing.T) { New().Add() }\n"),
		}, finding{"counter/add_test.go", "TestAdd", ruleNoUnexported}, finding{"counter/add_test.go", "", ruleUnpaired})
	})
	t.Run("소스 옆의 외부 패키지 테스트는 테스트 전용 디렉터리로 옮기라고 한다", func(t *testing.T) {
		assertViolations(t, fstest.MapFS{
			"counter/counter.go":      file(counterSource),
			"counter/counter_test.go": file("package counter_test\n"),
		}, finding{"counter/counter_test.go", "", ruleExternal})
	})
}

func TestCheckSkipped(t *testing.T) {
	violating := "package counter\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) { New().Add() }\n"
	for name, dir := range map[string]string{
		"점으로 시작하는 디렉터리":   ".work/counter",
		"밑줄로 시작하는 디렉터리":   "_old/counter",
		"testdata":        "counter/testdata/counter",
		"vendor":          "vendor/example.com/counter",
		"go.mod가 있는 디렉터리": "tools",
	} {
		t.Run(name+"는 검사하지 않는다", func(t *testing.T) {
			assertViolations(t, fstest.MapFS{
				"go.mod":                 file("module example.com/m\n"),
				"tools/go.mod":           file("module example.com/tools\n"),
				dir + "/counter.go":      file(counterSource),
				dir + "/counter_test.go": file(violating),
			})
		})
	}
	t.Run("생성한 테스트 파일은 검사하지 않는다", func(t *testing.T) {
		assertViolations(t, fstest.MapFS{
			"counter/counter.go":           file(counterSource),
			"counter/zz_generated_test.go": file("// Code generated by gen. DO NOT EDIT.\n\n" + violating),
		})
	})
}
