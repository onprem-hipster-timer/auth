package main

import (
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/yaml"
)

// renderedFile은 kubectl kustomize로 렌더링한 매니페스트 파일이다. 비어 있지 않으면 TestRenderedObjects가 검사한다. CI의 kubernetes
// 작업이 구성마다 넘긴다.
var renderedFile = flag.String("rendered", "", "kubectl kustomize로 렌더링한 매니페스트 파일")

// partOf는 deploy/kustomization.yaml이 이 구성의 모든 객체와 Pod에 붙이는 레이블이다.
const partOf = "app.kubernetes.io/part-of"

// renderedObject는 렌더링한 객체에서 테스트가 보는 필드다.
type renderedObject struct {
	Kind     string `json:"kind"`
	Metadata struct {
		Name   string            `json:"name"`
		Labels map[string]string `json:"labels"`
	} `json:"metadata"`
	Spec struct {
		Template struct {
			Metadata struct {
				Labels map[string]string `json:"labels"`
			} `json:"metadata"`
		} `json:"template"`
		JobTemplate struct {
			Spec struct {
				Template struct {
					Metadata struct {
						Labels map[string]string `json:"labels"`
					} `json:"metadata"`
				} `json:"template"`
			} `json:"spec"`
		} `json:"jobTemplate"`
	} `json:"spec"`
}

func TestRenderedObjects(t *testing.T) {
	if *renderedFile == "" {
		t.Skip("-rendered로 렌더링한 파일을 넘기면 검사한다")
	}
	data, err := os.ReadFile(*renderedFile)
	require.NoError(t, err)
	docs := strings.Split(string(data), "\n---\n")
	require.NotEmpty(t, docs)
	for _, doc := range docs {
		var o renderedObject
		require.NoError(t, yaml.Unmarshal([]byte(doc), &o))
		name := o.Kind + " " + o.Metadata.Name
		t.Run(name+"에 "+partOf+"=auth 레이블이 있다", func(t *testing.T) {
			assert.Equal(t, "auth", o.Metadata.Labels[partOf])
		})
		var pod map[string]string
		switch o.Kind {
		case "Deployment":
			pod = o.Spec.Template.Metadata.Labels
		case "CronJob":
			pod = o.Spec.JobTemplate.Spec.Template.Metadata.Labels
		default:
			continue
		}
		t.Run(name+"의 Pod에도 "+partOf+"=auth 레이블이 있다", func(t *testing.T) {
			assert.Equal(t, "auth", pod[partOf])
		})
	}
}
