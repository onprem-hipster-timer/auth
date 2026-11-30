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

	"github.com/onprem-hipster-timer/auth/internal/envvar"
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
		for _, want := range []string{"<Jsonnet 1>", "<Jsonnet 2>", "error 'cancel'", "identity_id"} {
			if !strings.Contains(got, want) {
				t.Errorf("%q가 없다", want)
			}
		}
	})
}

func TestKratosExtraBoxes(t *testing.T) {
	t.Run("JSON 상자가 처음이고 JSON이 가리키는 Jsonnet마다 번호 순서로 상자가 하나씩 있다", func(t *testing.T) {
		got, err := kratosExtra()
		if err != nil {
			t.Fatal(err)
		}
		titles := regexp.MustCompile(`(?m)^\?\?\? note "([^"]*)"$`).FindAllStringSubmatch(got, -1)
		if len(titles) == 0 || titles[0][1] != "Kratos 추가 설정(JSON)" || !strings.HasPrefix(got, titles[0][0]+"\n\n    ```json\n") {
			t.Fatalf("첫 상자 %q", titles)
		}
		var referenced []string
		for _, m := range regexp.MustCompile(`<Jsonnet (\d+)>`).FindAllStringSubmatch(got, -1) {
			if !slices.Contains(referenced, m[1]) {
				referenced = append(referenced, m[1])
			}
		}
		var boxes []string
		for _, title := range titles[1:] {
			m := regexp.MustCompile(`^Jsonnet (\d+)\(([^():"]+)\)$`).FindStringSubmatch(title[1])
			if m == nil {
				t.Fatalf("상자 제목 %q", title[1])
			}
			boxes = append(boxes, m[1])
		}
		if want := []string{"1", "2"}; !slices.Equal(referenced, want) || !slices.Equal(boxes, want) {
			t.Fatalf("JSON이 가리키는 번호 %q, 상자 번호 %q", referenced, boxes)
		}
	})
	t.Run("제목의 큰따옴표는 바꾸고 다른 위치는 코드 블록 앞 줄에 적으며 내용은 네 칸 들여 쓴다", func(t *testing.T) {
		got := collapsed(`a "b"(c)`, []string{"`d`", "`e`"}, "jsonnet", "x\n\n  y\n")
		want := "??? note \"a &quot;b&quot;(c)\"\n\n    이 Jsonnet을 함께 쓰는 위치 `d`, `e`\n\n    ```jsonnet\n    x\n\n      y\n    ```\n"
		if got != want {
			t.Fatalf("상자:\n%s", got)
		}
	})
}

func TestChecksFlow(t *testing.T) {
	t.Run("순서도에는 policy.CheckSteps의 단계가 순서대로 하나씩 있고 한 줄에 checksFlowRow개씩 놓인다", func(t *testing.T) {
		var got []string
		row := 0
		for _, line := range strings.Split(checksFlow(policy.CheckSteps), "\n") {
			if strings.HasPrefix(line, "    subgraph row") {
				row++
				continue
			}
			m := regexp.MustCompile(`^        s(\d+)\["<b>(\d+)\. ([^"<]*)</b>`).FindStringSubmatch(line)
			if m == nil {
				continue
			}
			if n := strconv.Itoa(len(got) + 1); m[1] != n || m[2] != n {
				t.Errorf("%d번째 단계 노드가 s%s이고 번호가 %s다", len(got)+1, m[1], m[2])
			}
			if want := len(got)/checksFlowRow + 1; row != want {
				t.Errorf("%d번째 단계가 %d번째 줄에 있다(%d번째 줄이어야 한다)", len(got)+1, row, want)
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
}

func TestChecksFlowLayout(t *testing.T) {
	t.Run("단계를 줄 안에서 왼쪽에서 오른쪽으로 잇고 줄끼리 위에서 아래로 이으며 거부 응답과 환경 변수를 노드에 적는다", func(t *testing.T) {
		setting := envvar.Var{Name: "A_ENABLED"}
		steps := []policy.CheckStep{
			{Name: `"a" 단계`, Responses: []policy.Response{{Status: 400, Body: `{"error":{"id":"x\"y"}}`}, {Status: 502, Body: `{}`}}},
			{Name: "b", Responses: []policy.Response{{Status: 429, Body: `{}`}}, Setting: &setting},
		}
		for range 3 {
			steps = append(steps, policy.CheckStep{Name: "c", Responses: []policy.Response{{Status: 400, Body: `{}`}}})
		}
		want := "```mermaid\nflowchart TB\n" +
			"    start([\"Kratos로 가는 요청\"])\n" +
			"    subgraph row1 [\" \"]\n" +
			"        direction LR\n" +
			"        s1[\"<b>1. #quot;a#quot; 단계</b><br/>거부 시 400 x#quot;y<br/>502\"]\n" +
			"        s2[\"<b>2. b</b><br/>거부 시 429<br/>A_ENABLED\"]\n" +
			"        s1 --> s2\n" +
			"        s3[\"<b>3. c</b><br/>거부 시 400\"]\n" +
			"        s2 --> s3\n" +
			"        s4[\"<b>4. c</b><br/>거부 시 400\"]\n" +
			"        s3 --> s4\n" +
			"    end\n" +
			"    subgraph row2 [\" \"]\n" +
			"        direction LR\n" +
			"        s5[\"<b>5. c</b><br/>거부 시 400\"]\n" +
			"    end\n" +
			"    done([\"Kratos로 전달\"])\n" +
			"    start --> row1\n" +
			"    row1 --> row2\n" +
			"    row2 --> done\n" +
			"    classDef step fill:transparent,stroke:#00ADD8,stroke-width:2px\n" +
			"    classDef edge fill:transparent,stroke:#607D8B,stroke-width:2px\n" +
			"    classDef row fill:transparent,stroke:transparent\n" +
			"    class s1,s2,s3,s4,s5 step\n" +
			"    class start,done edge\n" +
			"    class row1,row2 row\n" +
			"```\n"
		if flow := checksFlow(steps); flow != want {
			t.Fatalf("순서도:\n%s", flow)
		}
	})
}
