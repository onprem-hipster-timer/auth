// policy는 Envoy가 ext_proc로 묻는 gRPC 서버다. layout.PolicyHost:PolicyPort에서 받는다. 같은 주소에서 표준 gRPC 상태 확인
// (grpc.health.v1)에도 응답한다.
//
// 읽는 환경 변수는 envvar.Policy다. CLIENT_ID_METADATA_ENABLED를 켜고 CLIENT_ID_METADATA_RESOLVER를 설정했으면 Smokescreen의 DNS
// 질의도 layout.ResolverHost:ResolverPort의 UDP에서 받아 Envoy를 거쳐 그 주소로 넘긴다(smokescreen.ListenResolver).
//
// 설정 제출의 세션은 같은 인스턴스의 Kratos 공개 API(layout.KratosHost:KratosPort)의 /sessions/whoami로 찾는다.
//
// policy consent는 gRPC 서버 대신 인가 서비스(internal/consent)를 layout.ConsentHost:ConsentPort에서 실행한다. 읽는 환경 변수는
// envvar.Consent다. 값을 사용할 수 없으면 종료 코드 1로 종료한다.
//
// policy hook-client는 Envoy 훅 리스너가 ext_proc로 묻는 hook-client(internal/extproc/hooktoken)를
// layout.HookClientHost:HookClientPort에서 실행한다. 환경 변수는 읽지 않고 config가 쓴 훅 클라이언트 파일(layout.HookClientDir의
// layout.HookClientFile)을 읽는다. 파일을 사용할 수 없으면 종료 코드 1로 종료한다.
//
// policy config는 서버를 실행하지 않고 환경 변수로 읽은 Envoy 설정과 Kratos, Hydra 추가 설정을 configDir/envoy.json,
// configDir/kratos.json, configDir/hydra.json에, Smokescreen 설정(smokescreen.Config)을 configDir/smokescreen.json에
// 쓰고 종료한다. --kratos-environment, --hydra-environment에 경로를 주면 그 경로에
// Kratos, Hydra 환경 파일(environment.go)과 훅 클라이언트 파일(envoyconfig.HookClientFile, KRATOS_HOOK_URL을 설정하지 않았으면 빈
// 파일)도 쓴다. 쓰기 전에 envvar.Policy를 서버 시작과 같은 함수(extproc.ServerFromEnv)로 검사하고,
// Kratos, Hydra가 읽는 값 중 실행되지 않는 값(checkServiceEnv)과 인가 서비스의 envvar.Consent, 운영자의 Kratos, Hydra 설정
// 파일(checkOperatorFiles)도 검사한다. 값 하나라도 사용할 수 없으면 파일을 쓰지 않고
// 종료 코드 1로 종료한다.
package main

import (
	"context"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"

	"github.com/onprem-hipster-timer/auth/internal/clientid/clientconfig"
	"github.com/onprem-hipster-timer/auth/internal/clientid/smokescreen"
	"github.com/onprem-hipster-timer/auth/internal/config/envoyconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/envvar"
	"github.com/onprem-hipster-timer/auth/internal/config/hydraconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/kratosconfig"
	"github.com/onprem-hipster-timer/auth/internal/config/layout"
	"github.com/onprem-hipster-timer/auth/internal/consent"
	"github.com/onprem-hipster-timer/auth/internal/extproc"
	"github.com/onprem-hipster-timer/auth/internal/ory/whoami"
)

func main() {
	if len(os.Args) >= 2 && os.Args[1] == "config" {
		out, err := configArgs(os.Args[2:])
		if err == nil {
			err = writeConfig(configDir, out)
		}
		if err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "consent" {
		log.Fatal(serveConsent())
	}
	if len(os.Args) == 2 && os.Args[1] == "hook-client" {
		if err := serveHookClient(); err != nil {
			log.Fatal(err)
		}
		return
	}
	var lc net.ListenConfig
	address := net.JoinHostPort(layout.PolicyHost, strconv.Itoa(layout.PolicyPort))
	lis, err := lc.Listen(context.Background(), "tcp", address)
	if err != nil {
		log.Fatal(err)
	}
	settings, err := extproc.ServerFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	kratosURL := "http://" + net.JoinHostPort(layout.KratosHost, strconv.Itoa(layout.KratosPort))
	settings.Rules.Sessions = whoami.New(kratosURL)
	if settings.ClientIDs != nil && envvar.ClientIDMetadataResolver.Value() != "" {
		if _, err := smokescreen.ListenResolver(context.Background()); err != nil {
			log.Fatal(err)
		}
	}
	server := extproc.NewGRPCServer(settings)
	log.Fatal(server.Serve(lis))
}

// configDir는 policy config가 설정 파일을 쓰는 디렉터리다. deploy/compose.yaml이 Envoy와 공유하는 볼륨을 이 경로에 연결한다.
const configDir = "/config"

// writeConfig는 Envoy 설정을 dir/envoy.json에, Kratos, Hydra 추가 설정을 dir/kratos.json, dir/hydra.json에, Smokescreen 설정을
// dir/smokescreen.json에 쓰고, out에 경로가
// 있으면 Kratos, Hydra 환경 파일을 그 경로에 쓴다. 모든 값을 검사한 뒤에 쓰고,
// 같은 디렉터리의 임시 파일에 쓴 뒤 이름을 바꿔 읽는 쪽이 쓰는 중인 파일을 읽지 않게 한다.
func writeConfig(dir string, out environmentPaths) error {
	if _, err := extproc.ServerFromEnv(); err != nil {
		return err
	}
	if err := checkServiceEnv(); err != nil {
		return err
	}
	if _, err := consent.UIURLFromEnv(); err != nil {
		return err
	}
	settings, err := envoyconfig.FromEnv()
	if err != nil {
		return err
	}
	hooks, err := kratosconfig.FromEnv()
	if err != nil {
		return err
	}
	envoy, err := envoyconfig.Render(settings)
	if err != nil {
		return err
	}
	kratos, err := kratosconfig.Render(hooks)
	if err != nil {
		return err
	}
	hydra, err := hydraconfig.Render(consent.ClaimNames, supportedScopes())
	if err != nil {
		return err
	}
	if err := checkOperatorFiles(kratos, hydra); err != nil {
		return err
	}
	kratosEnvironment, hydraEnvironment, err := renderEnvironments()
	if err != nil {
		return err
	}
	hookClient, err := envoyconfig.HookClientFile(settings.KratosHook, out.previousHookClient())
	if err != nil {
		return err
	}
	for _, f := range []struct {
		path string
		data []byte
		perm os.FileMode
	}{
		{filepath.Join(dir, "envoy.json"), envoy, 0o644}, {filepath.Join(dir, "kratos.json"), kratos, 0o644},
		{filepath.Join(dir, "hydra.json"), hydra, 0o644}, {dir + "/smokescreen.json", smokescreen.Config(), 0o644},
		{out.kratos, kratosEnvironment, environmentPerm}, {out.hydra, hydraEnvironment, environmentPerm},
		{out.hookClientFile(layout.HookClientFile), hookClient, 0o644},
	} {
		if f.path == "" {
			continue
		}
		if err := writeFile(f.path, f.data, f.perm); err != nil {
			return err
		}
	}
	return nil
}

// supportedScopes는 discovery 문서의 scopes_supported에 더할 scope다. CLIENT_ID_METADATA_ENABLED를 켜면 client_id가 https
// 주소인 클라이언트의 읽기, 쓰기 scope이고, 끄면 없다. 값은 extproc.ServerFromEnv가 먼저 검사한다.
func supportedScopes() []string {
	enabled, errEnabled := envvar.ClientIDMetadataEnabled.Bool()
	settings, errSettings := clientconfig.FromEnv()
	if !enabled || errEnabled != nil || errSettings != nil {
		return nil
	}
	return settings.ResourceScopes()
}

// writeFile은 data를 path에 perm 권한으로 쓴다. 임시 파일에 쓴 뒤 이름을 바꾼다.
func writeFile(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
