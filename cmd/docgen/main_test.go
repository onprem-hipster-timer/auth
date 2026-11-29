package main

import (
	"bytes"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/onprem-hipster-timer/auth/internal/policy"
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

func TestChecksFlow(t *testing.T) {
	t.Run("순서도에는 policy.CheckSteps의 단계가 순서대로 하나씩 있다", func(t *testing.T) {
		var got []string
		for _, m := range regexp.MustCompile(`(?m)^    s(\d+)\["<b>(\d+)\. ([^"<]*)</b>`).FindAllStringSubmatch(checksFlow(policy.CheckSteps), -1) {
			if n := strconv.Itoa(len(got) + 1); m[1] != n || m[2] != n {
				t.Errorf("%d번째 단계 노드가 s%s이고 번호가 %s다", len(got)+1, m[1], m[2])
			}
			got = append(got, m[3])
		}
		var want []string
		for _, step := range policy.CheckSteps {
			want = append(want, step.Name)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("단계 %q, CheckSteps %q", got, want)
		}
	})
	t.Run("단계를 위에서 아래로 한 줄로 잇고 거부 응답과 환경 변수를 노드에 적으며 거부 노드를 두지 않는다", func(t *testing.T) {
		setting := policy.EnvVar{Name: "A_ENABLED"}
		flow := checksFlow([]policy.CheckStep{
			{Name: `"a" 단계`, Responses: []policy.Response{{Status: 400, Body: `{"error":{"id":"x\"y"}}`}, {Status: 502, Body: `{}`}}},
			{Name: "b", Responses: []policy.Response{{Status: 429, Body: `{}`}}, Setting: &setting},
		})
		want := "```mermaid\nflowchart TB\n" +
			"    start([\"Kratos로 가는 요청\"])\n" +
			"    s1[\"<b>1. #quot;a#quot; 단계</b><br/>거부 시 400 x#quot;y · 502\"]\n" +
			"    s2[\"<b>2. b</b><br/>거부 시 429<br/>A_ENABLED\"]\n" +
			"    done([\"Kratos로 전달\"])\n" +
			"    start --> s1\n" +
			"    s1 --> s2\n" +
			"    s2 --> done\n" +
			"    classDef step fill:transparent,stroke:#00ADD8,stroke-width:2px\n" +
			"    classDef edge fill:transparent,stroke:#607D8B,stroke-width:2px\n" +
			"    class s1,s2 step\n" +
			"    class start,done edge\n" +
			"```\n"
		if flow != want {
			t.Fatalf("순서도:\n%s", flow)
		}
	})
}
