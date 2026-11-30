package main

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestRenderMatchesDocs(t *testing.T) {
	t.Run("생성한 표가 저장소의 docs/_generated와 같다", func(t *testing.T) {
		entries, err := os.ReadDir("../../docs/_generated")
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		got, err := render(os.DirFS("../.."))
		if err != nil {
			t.Fatal(err)
		}
		var want []string
		for name, content := range got {
			want = append(want, name)
			committed, err := os.ReadFile("../../docs/_generated/" + name)
			if err != nil || !bytes.Equal(committed, content) {
				t.Errorf("docs/_generated/%s가 생성 결과와 다르다. go run ./cmd/docgen docs/_generated로 다시 만든다", name)
			}
		}
		slices.Sort(want)
		if !slices.Equal(names, want) {
			t.Errorf("docs/_generated의 파일 %v가 생성 결과 %v와 다르다", names, want)
		}
	})
}

// deployFiles는 env.example과 compose.yaml 내용으로 만든 저장소 루트다.
func deployFiles(example, compose string) fstest.MapFS {
	return fstest.MapFS{
		"deploy/env.example":  {Data: []byte(example)},
		"deploy/compose.yaml": {Data: []byte(compose)},
	}
}

func TestDotenv(t *testing.T) {
	const compose = "services:\n  a:\n    image: ${IMAGE:?IMAGE가 필요함}\n    environment:\n      MODE: ${MODE:-}\n"
	t.Run("주석, 값, Compose 파일의 필수 참조로 행을 만든다", func(t *testing.T) {
		rows, err := dotenv(deployFiles("# 머리말\n\n# 이미지 이름\nIMAGE=\n# 실행 모드\nMODE=fast\n", compose))
		if err != nil {
			t.Fatal(err)
		}
		want := [][]string{
			{"변수", "필수", "기본값", "설명"},
			{"`IMAGE`", "예", "없음", "이미지 이름"},
			{"`MODE`", "아니요", "`fast`", "실행 모드"},
		}
		if !slices.EqualFunc(rows, want, slices.Equal) {
			t.Fatalf("행 %q", rows)
		}
	})
	for _, c := range []struct {
		name, example, compose, mention string
	}{
		{"변수 바로 위에 주석이 없으면 오류다", "# 이미지 이름\nIMAGE=\nMODE=\n", compose, "MODE"},
		{"주석과 변수 사이에 빈 줄이 있으면 오류다", "# 이미지 이름\nIMAGE=\n# 실행 모드\n\nMODE=\n", compose, "MODE"},
		{"Compose 파일이 참조하는 변수가 env.example에 없으면 오류다", "# 이미지 이름\nIMAGE=\n", compose, "MODE"},
		{"env.example의 변수를 Compose 파일이 참조하지 않으면 오류다", "# 이미지 이름\nIMAGE=\n# 실행 모드\nMODE=\n# 남는 값\nEXTRA=\n",
			compose, "EXTRA"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := dotenv(deployFiles(c.example, c.compose))
			if err == nil || !strings.Contains(err.Error(), c.mention) {
				t.Fatalf("오류 %v", err)
			}
		})
	}
}

func TestKratosExtra(t *testing.T) {
	t.Run("추가 설정의 base64 값은 모두 번호로 바뀌고 번호마다 풀어 쓴 Jsonnet이 있다", func(t *testing.T) {
		got, err := kratosExtra()
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(got, "\n") {
			if strings.Contains(line, base64Prefix) && !strings.Contains(line, base64Prefix+"<Jsonnet ") {
				t.Errorf("base64 값이 그대로 남았다: %s", line)
			}
		}
		for _, want := range []string{"<Jsonnet 1>", "<Jsonnet 2>", "<Jsonnet 3>", "**Jsonnet 3**", "error 'cancel'", "email_verified"} {
			if !strings.Contains(got, want) {
				t.Errorf("%q가 없다", want)
			}
		}
	})
}
