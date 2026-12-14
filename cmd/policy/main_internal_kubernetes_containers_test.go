package main

import (
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// configFlags는 args에서 -c 뒤에 적은 설정 파일이다.
func configFlags(args []string) []string {
	var files []string
	for i, arg := range args {
		if arg == "-c" && i+1 < len(args) {
			files = append(files, args[i+1])
		}
	}
	return files
}

// containerNames는 cs의 이름이다.
func containerNames(cs []k8sContainer) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Name)
	}
	return out
}

func TestKubernetesPod(t *testing.T) {
	pod := deploymentPod(t)
	t.Run("init 컨테이너는 config, kratos-migrate, hydra-migrate 순서다", func(t *testing.T) {
		require.Equal(t, []string{"config", "kratos-migrate", "hydra-migrate"}, containerNames(pod.InitContainers))
	})
	t.Run("Pod는 envoy, policy, consent, smokescreen, kratos, hydra, hook-client를 함께 실행한다", func(t *testing.T) {
		want := []string{"envoy", "policy", "consent", "smokescreen", "kratos", "hydra", "hook-client"}
		require.Equal(t, want, containerNames(pod.Containers))
	})
}

// cleanupServices는 정리 서비스마다 deploy/compose.yaml에서 extends로 설정을 그대로 쓰는 서비스다.
var cleanupServices = map[string]string{"kratos-cleanup": "kratos", "hydra-janitor": "hydra"}

func TestKubernetesImages(t *testing.T) {
	compose := composeServices(t)
	pods := map[string]k8sPod{
		"deployment.yaml": deploymentPod(t), "kratos-cleanup.yaml": cronJobPod(t, "kratos-cleanup"),
		"hydra-janitor.yaml": cronJobPod(t, "hydra-janitor"),
	}
	for file, pod := range pods {
		for _, c := range slices.Concat(pod.InitContainers, pod.Containers) {
			t.Run(file+"의 "+c.Name+"는 deploy/compose.yaml의 같은 서비스와 같은 이미지다", func(t *testing.T) {
				want := compose[c.Name].Image
				// deploy/compose.yaml의 두 정리 서비스는 extends로 kratos, hydra의 이미지를 쓴다
				if base, ok := cleanupServices[c.Name]; ok {
					want = compose[base].Image
				}
				if strings.HasPrefix(want, "${POLICY_IMAGE") {
					want = "policy"
				}
				if strings.HasPrefix(want, "${SMOKESCREEN_IMAGE") {
					want = "smokescreen"
				}
				require.NotEmpty(t, want, "deploy/compose.yaml에 %s 서비스가 없음", c.Name)
				require.Equal(t, want, c.Image)
			})
			t.Run(file+"의 "+c.Name+"는 NET_RAW 권한을 뺀다", func(t *testing.T) {
				require.Contains(t, c.SecurityContext.Capabilities.Drop, "NET_RAW")
			})
		}
	}
}

// policyImageUser는 policy 이미지의 사용자(uid)다. .ko.yaml의 기본 이미지가 정한다.
const policyImageUser = 65532

// fsGroups는 v 안의 모든 fsGroup 값이다.
func fsGroups(v any) []any {
	var out []any
	switch v := v.(type) {
	case map[string]any:
		for k, e := range v {
			if k == "fsGroup" {
				out = append(out, e)
				continue
			}
			out = append(out, fsGroups(e)...)
		}
	case []any:
		for _, e := range v {
			out = append(out, fsGroups(e)...)
		}
	}
	return out
}

func TestKubernetesFSGroup(t *testing.T) {
	found := map[string][]any{}
	require.NoError(t, filepath.WalkDir("../../deploy/kubernetes", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		var doc any
		file := strings.TrimPrefix(path, "../../")
		readYAML(t, file, &doc)
		if groups := fsGroups(doc); len(groups) > 0 {
			found[file] = groups
		}
		return nil
	}))
	require.Contains(t, found, "deploy/kubernetes/deployment.yaml")
	for file, groups := range found {
		t.Run(file+"의 fsGroup은 policy 이미지의 사용자라서 config가 쓴 파일을 그룹 권한으로 읽는다", func(t *testing.T) {
			for _, g := range groups {
				require.EqualValues(t, policyImageUser, g)
			}
		})
	}
}

func TestKubernetesCleanupJobs(t *testing.T) {
	serve := byName(deploymentPod(t))
	for job, service := range cleanupServices {
		pod := cronJobPod(t, job)
		t.Run(job+"는 auth의 config와 같은 init 컨테이너로 설정을 만든다", func(t *testing.T) {
			require.Len(t, pod.InitContainers, 1)
			require.Equal(t, serve["config"], pod.InitContainers[0])
		})
		t.Run(job+"는 "+service+" 컨테이너와 같은 설정 파일을 같은 순서로 읽고 같은 운영자 설정을 받는다", func(t *testing.T) {
			require.Len(t, pod.Containers, 1)
			require.Equal(t, configFlags(serve[service].Args), configFlags(pod.Containers[0].Args))
			require.Equal(t, serve[service].EnvFrom, pod.Containers[0].EnvFrom)
		})
		t.Run(job+"의 Pod는 app.kubernetes.io/name이 "+job+"라서 auth Pod를 고르는 레이블에 맞지 않는다", func(t *testing.T) {
			var c struct {
				Spec struct {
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
			readYAML(t, "deploy/kubernetes/cleanup/"+job+".yaml", &c)
			require.Equal(t, job, c.Spec.JobTemplate.Spec.Template.Metadata.Labels["app.kubernetes.io/name"])
		})
		t.Run(job+"는 실패해도 다시 실행하지 않는다", func(t *testing.T) {
			require.Equal(t, "Never", pod.RestartPolicy)
		})
	}
}

func TestKubernetesRevisionHistory(t *testing.T) {
	var d struct {
		Spec struct {
			RevisionHistoryLimit *int `json:"revisionHistoryLimit"`
		} `json:"spec"`
	}
	readYAML(t, "deploy/kubernetes/deployment.yaml", &d)
	t.Run("auth Deployment는 이전 ReplicaSet을 남기지 않는다", func(t *testing.T) {
		require.NotNil(t, d.Spec.RevisionHistoryLimit)
		require.Zero(t, *d.Spec.RevisionHistoryLimit)
	})
}

func TestKubernetesHookClient(t *testing.T) {
	var compose struct {
		Services map[string]struct {
			Entrypoint []string `json:"entrypoint"`
		} `json:"services"`
	}
	readYAML(t, "deploy/compose.yaml", &compose)
	pod := deploymentPod(t)
	t.Run("hook-client 컨테이너는 deploy/compose.yaml의 hook-client 서비스와 같은 명령을 실행한다", func(t *testing.T) {
		// Compose 파일에서는 $를 $$로 적는다
		want := compose.Services["hook-client"].Entrypoint
		require.Len(t, want, 3)
		want[2] = strings.ReplaceAll(want[2], "$$", "$")
		require.Equal(t, want, byName(pod)["hook-client"].Command)
	})
	t.Run("훅 클라이언트 파일의 볼륨은 config, envoy, hook-client만 연결하고 메모리에 둔다", func(t *testing.T) {
		require.Equal(t, []string{"config", "envoy", "hook-client"}, mountedBy(t, pod, "config", "/hook-client"))
		for _, v := range pod.Volumes {
			if v.Name == "hook-client" {
				require.NotNil(t, v.EmptyDir)
				require.Equal(t, "Memory", v.EmptyDir.Medium)
			}
		}
	})
}
