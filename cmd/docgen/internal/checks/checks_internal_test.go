package checks

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/policy"
)

func TestFlow(t *testing.T) {
	t.Run("순서도에는 policy.CheckSteps의 단계가 순서대로 하나씩 있고 한 줄에 checksFlowRow개씩 놓인다", func(t *testing.T) {
		var got []string
		row := 0
		for _, line := range strings.Split(Flow(policy.CheckSteps), "\n") {
			if strings.HasPrefix(line, "    subgraph row") {
				row++
				continue
			}
			m := regexp.MustCompile(`^        s(\d+)\["<b>(\d+)\. ([^"<]*)</b>`).FindStringSubmatch(line)
			if m == nil {
				continue
			}
			n := strconv.Itoa(len(got) + 1)
			assert.Equal(t, n, m[1], "%d번째 단계 노드", len(got)+1)
			assert.Equal(t, n, m[2], "%d번째 단계 번호", len(got)+1)
			assert.Equal(t, len(got)/checksFlowRow+1, row, "%d번째 단계의 줄", len(got)+1)
			got = append(got, m[3])
		}
		var want []string
		for _, step := range policy.CheckSteps {
			want = append(want, step.Name)
		}
		require.Equal(t, want, got, "순서도의 단계와 CheckSteps")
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
		require.Equal(t, want, Flow(steps))
	})
}
