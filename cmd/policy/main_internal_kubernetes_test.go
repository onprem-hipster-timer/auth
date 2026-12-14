package main

import (
	"maps"
	"os"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/yaml"

	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
)

// k8sContainer는 deploy/kubernetes의 컨테이너에서 테스트가 보는 필드다.
type k8sContainer struct {
	Name    string   `json:"name"`
	Image   string   `json:"image"`
	Command []string `json:"command"`
	Args    []string `json:"args"`
	Env     []struct {
		Name      string `json:"name"`
		ValueFrom struct {
			SecretKeyRef struct {
				Name     string `json:"name"`
				Key      string `json:"key"`
				Optional bool   `json:"optional"`
			} `json:"secretKeyRef"`
		} `json:"valueFrom"`
	} `json:"env"`
	EnvFrom []struct {
		SecretRef struct {
			Name string `json:"name"`
		} `json:"secretRef"`
	} `json:"envFrom"`
	VolumeMounts []struct {
		Name      string `json:"name"`
		MountPath string `json:"mountPath"`
	} `json:"volumeMounts"`
	SecurityContext struct {
		Capabilities struct {
			Drop []string `json:"drop"`
		} `json:"capabilities"`
	} `json:"securityContext"`
}

// k8sPod는 Pod 템플릿의 spec이다.
type k8sPod struct {
	InitContainers  []k8sContainer `json:"initContainers"`
	Containers      []k8sContainer `json:"containers"`
	RestartPolicy   string         `json:"restartPolicy"`
	SecurityContext struct {
		FSGroup *int64 `json:"fsGroup"`
	} `json:"securityContext"`
	Volumes []struct {
		Name     string `json:"name"`
		EmptyDir *struct {
			Medium string `json:"medium"`
		} `json:"emptyDir"`
	} `json:"volumes"`
}

// readYAML은 저장소 루트 기준 path의 YAML을 out에 읽는다.
func readYAML(t *testing.T, path string, out any) {
	t.Helper()
	data, err := os.ReadFile("../../" + path)
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(data, out))
}

// deploymentPod는 deploy/kubernetes/deployment.yaml의 Pod spec이다.
func deploymentPod(t *testing.T) k8sPod {
	t.Helper()
	var d struct {
		Spec struct {
			Template struct {
				Spec k8sPod `json:"spec"`
			} `json:"template"`
		} `json:"spec"`
	}
	readYAML(t, "deploy/kubernetes/deployment.yaml", &d)
	return d.Spec.Template.Spec
}

// cronJobPod는 deploy/kubernetes/cleanup/name.yaml(CronJob)의 Pod spec이다.
func cronJobPod(t *testing.T, name string) k8sPod {
	t.Helper()
	var c struct {
		Spec struct {
			JobTemplate struct {
				Spec struct {
					Template struct {
						Spec k8sPod `json:"spec"`
					} `json:"template"`
				} `json:"spec"`
			} `json:"jobTemplate"`
		} `json:"spec"`
	}
	readYAML(t, "deploy/kubernetes/cleanup/"+name+".yaml", &c)
	return c.Spec.JobTemplate.Spec.Template.Spec
}

// composeServices는 deploy/compose.yaml의 서비스마다 이미지와 environment다.
func composeServices(t *testing.T) map[string]struct {
	Image       string            `json:"image"`
	Environment map[string]string `json:"environment"`
} {
	t.Helper()
	var compose struct {
		Services map[string]struct {
			Image       string            `json:"image"`
			Environment map[string]string `json:"environment"`
		} `json:"services"`
	}
	readYAML(t, "deploy/compose.yaml", &compose)
	return compose.Services
}

// byName은 pod의 init 컨테이너와 컨테이너를 이름으로 찾는다.
func byName(pod k8sPod) map[string]k8sContainer {
	out := map[string]k8sContainer{}
	for _, c := range slices.Concat(pod.InitContainers, pod.Containers) {
		out[c.Name] = c
	}
	return out
}

// envNames는 c가 auth-env Secret의 같은 이름 키에서 받는 변수 이름이다. 다른 방법으로 받는 변수가 있으면 실패한다.
func envNames(t *testing.T, c k8sContainer) []string {
	t.Helper()
	var names []string
	for _, e := range c.Env {
		ref := e.ValueFrom.SecretKeyRef
		assert.Equal(t, "auth-env", ref.Name, "%s의 %s", c.Name, e.Name)
		assert.Equal(t, e.Name, ref.Key, "%s의 %s", c.Name, e.Name)
		assert.True(t, ref.Optional, "%s의 %s는 .env에 없어도 기본값을 쓴다", c.Name, e.Name)
		names = append(names, e.Name)
	}
	return slices.Sorted(slices.Values(names))
}

// varNames는 vars의 이름을 중복 없이 정렬한 것이다.
func varNames(vars ...[]envvar.Var) []string {
	var out []string
	for _, v := range slices.Concat(vars...) {
		if !slices.Contains(out, v.Name) {
			out = append(out, v.Name)
		}
	}
	return slices.Sorted(slices.Values(out))
}

func TestKubernetesPassesEnvVars(t *testing.T) {
	containers := byName(deploymentPod(t))
	compose := composeServices(t)
	for name, want := range map[string][]string{
		"config":  varNames(envvar.Policy, envvar.Config, serviceEnvVars, envvar.Consent, envvar.Removed),
		"policy":  varNames(envvar.Policy),
		"consent": varNames(envvar.Consent),
	} {
		t.Run(name+" 컨테이너는 Go가 읽는 변수만 .env의 Secret에서 받는다", func(t *testing.T) {
			require.Equal(t, want, envNames(t, containers[name]))
		})
		t.Run(name+" 컨테이너는 deploy/compose.yaml의 "+name+" 서비스와 같은 변수를 받는다", func(t *testing.T) {
			require.Equal(t, slices.Sorted(maps.Keys(compose[name].Environment)), envNames(t, containers[name]))
		})
	}
	for name, secret := range map[string]string{"kratos": "kratos-env", "hydra": "hydra-env"} {
		t.Run(name+" 컨테이너는 운영자의 "+secret+" 밖의 환경 변수를 받지 않는다", func(t *testing.T) {
			c := containers[name]
			require.Empty(t, c.Env)
			require.Len(t, c.EnvFrom, 1)
			require.Equal(t, secret, c.EnvFrom[0].SecretRef.Name)
		})
	}
	for _, name := range []string{"envoy", "smokescreen", "kratos-migrate", "hydra-migrate", "hook-client"} {
		t.Run(name+" 컨테이너는 환경 변수를 받지 않는다", func(t *testing.T) {
			require.Empty(t, containers[name].Env)
			require.Empty(t, containers[name].EnvFrom)
		})
	}
}
