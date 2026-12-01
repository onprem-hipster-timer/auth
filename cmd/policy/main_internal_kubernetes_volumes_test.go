package main

import (
	"path"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

// mountedBy는 pod에서 dir에 볼륨을 연결한 컨테이너(service)가 쓰는 볼륨을 연결한 init 컨테이너와 컨테이너의 이름이다.
func mountedBy(t *testing.T, pod k8sPod, service, dir string) []string {
	t.Helper()
	volume := ""
	for _, m := range byName(pod)[service].VolumeMounts {
		if m.MountPath == dir {
			volume = m.Name
		}
	}
	require.NotEmpty(t, volume, "%s에 %s를 연결한 볼륨이 없음", service, dir)
	var names []string
	for _, c := range slices.Concat(pod.InitContainers, pod.Containers) {
		for _, m := range c.VolumeMounts {
			if m.Name == volume {
				names = append(names, c.Name)
			}
		}
	}
	return slices.Sorted(slices.Values(names))
}

// environmentFile은 c가 -c로 읽는 마지막 설정 파일(환경 파일)이다.
func environmentFile(t *testing.T, c k8sContainer) string {
	t.Helper()
	files := configFlags(c.Args)
	require.NotEmpty(t, files, "%s에 -c가 없음", c.Name)
	return files[len(files)-1]
}

// configWrites는 config 컨테이너가 flag 뒤에 받은 경로다.
func configWrites(t *testing.T, pod k8sPod, flag string) string {
	t.Helper()
	args := byName(pod)["config"].Args
	i := slices.Index(args, flag)
	require.GreaterOrEqual(t, i, 0, "config에 %s가 없음", flag)
	require.Less(t, i+1, len(args))
	return args[i+1]
}

func TestKubernetesEnvironmentVolumes(t *testing.T) {
	deployment := deploymentPod(t)
	cases := []struct {
		file, service, reader string
		pod                   k8sPod
		kratos, hydra         []string
	}{
		{"deployment.yaml", "kratos", "hydra", deployment,
			[]string{"config", "kratos", "kratos-migrate"}, []string{"config", "hydra", "hydra-migrate"}},
		{"kratos-cleanup.yaml", "kratos-cleanup", "", cronJobPod(t, "kratos-cleanup"),
			[]string{"config", "kratos-cleanup"}, []string{"config"}},
		{"hydra-janitor.yaml", "", "hydra-janitor", cronJobPod(t, "hydra-janitor"),
			[]string{"config"}, []string{"config", "hydra-janitor"}},
	}
	for _, c := range cases {
		t.Run(c.file+"의 두 환경 파일 볼륨은 메모리에 둔다", func(t *testing.T) {
			for _, v := range c.pod.Volumes {
				if v.Name == "kratos-environment" || v.Name == "hydra-environment" {
					require.NotNil(t, v.EmptyDir, v.Name)
					require.Equal(t, "Memory", v.EmptyDir.Medium, v.Name)
				}
			}
		})
		kratosFile := configWrites(t, c.pod, "--kratos-environment")
		hydraFile := configWrites(t, c.pod, "--hydra-environment")
		t.Run(c.file+"에서 Kratos 환경 파일의 볼륨은 config와 Kratos 컨테이너만 연결한다", func(t *testing.T) {
			require.Equal(t, c.kratos, mountedBy(t, c.pod, "config", path.Dir(kratosFile)))
		})
		t.Run(c.file+"에서 Hydra 환경 파일의 볼륨은 config와 Hydra 컨테이너만 연결한다", func(t *testing.T) {
			require.Equal(t, c.hydra, mountedBy(t, c.pod, "config", path.Dir(hydraFile)))
		})
		for service, read := range map[string]struct{ file, reader string }{
			"Kratos": {kratosFile, c.service}, "Hydra": {hydraFile, c.reader},
		} {
			if read.reader == "" {
				continue
			}
			t.Run(c.file+"의 "+read.reader+"는 config가 쓴 "+service+" 환경 파일을 읽는다", func(t *testing.T) {
				require.Equal(t, read.file, environmentFile(t, byName(c.pod)[read.reader]))
			})
		}
	}
	for name, file := range map[string]string{
		"kratos-migrate": configWrites(t, deployment, "--kratos-environment"),
		"hydra-migrate":  configWrites(t, deployment, "--hydra-environment"),
	} {
		t.Run(name+"는 config가 쓴 환경 파일의 DSN을 읽는다", func(t *testing.T) {
			require.Equal(t, []string{file}, configFlags(byName(deployment)[name].Args))
		})
	}
}
