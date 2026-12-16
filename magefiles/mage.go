//go:build mage

package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"go/build"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/test/golden"
	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
)

const (
	registryPrefix         = "ghcr.io/nordsecurity/nordvpn-linux/"
	imageBuilder           = registryPrefix + "builder:1.5.3"
	imageGUIFlutter        = registryPrefix + "flutter:3.47.9-1.0.1"
	imageDepender          = registryPrefix + "depender:1.4.7"
	imageSnapPackager      = registryPrefix + "snaper:1.2.3"
	imageProtobufGenerator = registryPrefix + "generator:1.6.1"
	imageScanner           = registryPrefix + "scanner:1.1.0"
	imageTester            = registryPrefix + "tester:1.7.1"
	imageQAPeer            = registryPrefix + "qa-peer:1.0.6"
	imageRuster            = registryPrefix + "ruster:1.4.2"
	imageCodeQL            = registryPrefix + "codeql:1.0.2"

	dockerWorkDir  = "/opt"
	devPackageType = "source"

	qaPeerAddress = "http://qa-peer:8000/exec"
)

var guiDockerWorkDir = dockerWorkDir + "/gui"
var scriptPathPrefix = "."

const (
	packageTypeSnap = "snap"
	packageTypeRPM  = "rpm"
	packageTypeDeb  = "deb"
)

// Aliases shorthands for daily commands.
var Aliases = map[string]any{
	"bb":  Build.Binaries,
	"bbd": Build.BinariesDocker,
	"bd":  Build.Deb,
	"bdd": Build.DebDocker,
	"br":  Build.Rpm,
	"brd": Build.RpmDocker,
	"bs":  Build.Snap,
	"bsd": Build.SnapDocker,
	"ib":  Install.Binaries,
	"tg":  Test.Go,
	"tql": Test.Codeql,
}

// Build is used for native builds.
type Build mg.Namespace

// Generate is used for code generation.
type Generate mg.Namespace

// Install is used for putting binary in specific locations.
type Install mg.Namespace

// Run is used to run our application in specific environments
type Run mg.Namespace

// Test is used for various testing scenarios.
type Test mg.Namespace

// View is used for viewing information about the project.
type View mg.Namespace

//go:embed pre-commit.sh
var preCommitHook []byte

// installHookIfNordsec installs git-secrets and golangci-lint pre-commit hooks if git user belongs to Nord Security.
func installHookIfNordsec() error {
	nordsec, err := isNordsecUser()
	if err != nil {
		return err
	}
	if !nordsec {
		return nil
	}

	if err := installGitSecrets(); err != nil {
		return err
	}

	return installPreCommitHook()
}

// isNordsecUser check if git user is from nord security org
func isNordsecUser() (bool, error) {
	output, err := exec.Command("git", "config", "--get", "user.email").CombinedOutput()
	if err != nil {
		if werr, ok := err.(*exec.ExitError); ok {
			// Exit code 1 is returned when user.email is not configured.
			// Exit code 128 is returned when git repo is inaccessible (e.g., worktree with unavailable parent).
			// In these cases we skip the validation to allow builds without full git environment.
			if werr.ExitCode() != 1 && werr.ExitCode() != 128 {
				return false, fmt.Errorf("getting user.email from git config: %w", err)
			}
		} else {
			return false, fmt.Errorf("unknown error when getting user.email from git config: %w", err)
		}

		fmt.Println("Warning: git user.email is not configured or git repo is inaccessible.")
		return false, nil
	}

	return strings.Contains(string(output), "nordsec"), nil
}

func installGitSecrets() error {
	output, err := exec.Command("git", "secrets", "--list").CombinedOutput()
	if err != nil {
		return fmt.Errorf("fetching git-secrets providers: %w", err)
	}

	if !strings.Contains(string(output), "llt-secrets") {
		return fmt.Errorf("secret provider was not configured")
	}

	if _, err := exec.Command("git", "secrets", "--install", "--force").CombinedOutput(); err != nil {
		return fmt.Errorf("installing git-secrets hook: %w", err)
	}

	return nil
}

func installPreCommitHook() error {
	hookPath, err := exec.Command("git", "rev-parse", "--git-path", "hooks/pre-commit").Output()
	if err != nil {
		return fmt.Errorf("resolving pre-commit hook path: %w", err)
	}

	err = internal.FileWrite(strings.TrimSpace(string(hookPath)), preCommitHook, internal.PermUserRWXGroupRXOthersRX)
	if err != nil {
		return fmt.Errorf("overwriting pre-commit hook: %w", err)
	}

	return nil
}

// Coverage for pure Go
func (View) Coverage() error {
	return sh.Run("go", "tool", "cover", "-html=coverage.txt")
}

// Docs for the nordvpn application
func (View) Docs() error {
	fmt.Println("Open http://localhost:6060/pkg/nordvpn to view documentation")
	return sh.Run("godoc")
}

// Clean is used to clean build results.
func Clean() error {
	// cleanup regular build folders
	buildFolders := []string{"./bin", "./dist", "./build"}
	for _, folder := range buildFolders {
		if internal.FileExists(folder) {
			fmt.Println("Cleanup build folder:", folder)
			if err := sh.Run("rm", "-rf", folder); err != nil {
				return err
			}
		}
	}
	// cleanup folders left after building snap in docker
	// if folders do not exist - no problem, no error
	snapFolders := []string{"./parts", "./stage", "./prime"}
	for _, folder := range snapFolders {
		if internal.FileExists(folder) {
			fmt.Println("Cleanup snapcraft folder:", folder)
			if err := sh.Run("sudo", "rm", "-r", folder); err != nil {
				return err
			}
		}
	}
	// cleanup snap packages in current dir
	pattern := "*.snap"
	matches, err := filepath.Glob(pattern)
	if err == nil && len(matches) > 0 {
		fmt.Println("Cleanup snaps...")
		for _, snap := range matches {
			fmt.Println("Cleanup snap:", snap)
			// sudo is needed when snap is built using docker
			if err := sh.Run("sudo", "rm", snap); err != nil {
				return err
			}
		}
	}
	// not everybody have/use snapcraft
	if err := sh.Run("which", "snapcraft"); err == nil {
		fmt.Println("Cleanup snapcraft internals...")
		if err := sh.Run("snapcraft", "clean"); err != nil {
			return err
		}
	}

	return nil
}

// Download external dependencies
func Download() error {
	env, err := getEnv()
	if err != nil {
		return err
	}

	versions, err := getVersions()
	if err != nil {
		return err
	}

	if needsDownload(env, versions) {
		if err := ensureCIJobToken(env); err != nil {
			return err
		}
	}

	environment := mergeMaps(env, versions)

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	environment["WORKDIR"] = cwd
	return sh.RunWith(environment, "ci/check_dependencies.sh")
}

// needsDownload mirrors the checkout-completed-flag check in ci/check_dependencies.sh:
// returns true if any library required by FEATURES hasn't been downloaded yet.
func needsDownload(env, versions map[string]string) bool {
	features := env["FEATURES"]
	type entry struct {
		feature    string
		lib        string
		versionKey string
	}
	entries := []entry{
		{"telio", "libtelio", "LIBTELIO_VERSION"},
		{"drop", "libdrop", "LIBDROP_VERSION"},
		{"quench", "libquench", "LIBQUENCH_VERSION"},
		{"moose", "libmoose-worker", "LIBMOOSE_WORKER_VERSION"},
		{"moose", "libmoose-nordvpnapp", "LIBMOOSE_NORDVPNAPP_VERSION"},
	}
	for _, e := range entries {
		if !strings.Contains(features, e.feature) {
			continue
		}
		version := versions[e.versionKey]
		if version == "" {
			return true
		}
		flag := filepath.Join("bin", "deps", "lib", e.lib, version, "checkout-completed-flag")
		if !internal.FileExists(flag) {
			return true
		}
	}
	return false
}

// Download OpenVPN external dependencies
func DownloadOpenvpn() error {
	env, err := getEnv()
	if err != nil {
		return err
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	env["WORKDIR"] = cwd
	return sh.RunWith(env, "ci/openvpn/check_dependencies.sh")
}

// Data for Linux packages
func (Build) Data() error {
	if internal.FileExists("dist/data") {
		return nil
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	env := map[string]string{"WORKDIR": cwd}
	env["GOPATH"] = build.Default.GOPATH
	return sh.RunWith(env, "ci/data.sh")
}

// Notices for third party dependencies
func (Build) Notices() error {
	if internal.FileExists("dist/THIRD-PARTY-NOTICES.md") {
		return nil
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	env := map[string]string{"WORKDIR": cwd}
	return sh.RunWith(env, "ci/licenses.sh")
}

// Notices for third party dependencies
func (Build) NoticesDocker(ctx context.Context) error {
	if internal.FileExists("dist/THIRD-PARTY-NOTICES.md") {
		return nil
	}

	env, err := getEnv()
	if err != nil {
		return err
	}
	env["WORKDIR"] = dockerWorkDir
	env["GOCACHE"] = "/tmp/go-cache"
	if env["MOUNT_ROOT_GIT"] == "1" {
		newWorkdir := dockerWorkDir + "/app"
		scriptPathPrefix = newWorkdir
		env["WORKDIR"] = newWorkdir
	}
	return RunDocker(
		ctx,
		env,
		imageDepender,
		[]string{scriptPathPrefix + "/ci/licenses.sh"},
		env["WORKDIR"],
	)
}

func buildPackage(packageType string, buildFlags string) error {
	env, err := getEnv()
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	mg.Deps(Build.Data)
	mg.Deps(mg.F(buildBinaries, buildFlags))
	mg.Deps(Build.Notices)

	// do not build openvpn dependency if it already exists
	if !internal.FileExists(fmt.Sprintf("./bin/deps/openvpn/current/%s/openvpn", env["ARCH"])) {
		mg.Deps(Build.Openvpn)
	}

	env["WORKDIR"] = cwd
	switch packageType {
	case packageTypeSnap:
		if err := sh.RunWithV(env, "ci/build_snap.sh"); err != nil {
			return err
		}
		return reviewSnapPackage()
	case packageTypeDeb, packageTypeRPM:
		return sh.RunWithV(env, "ci/nfpm/build_packages_resources.sh", packageType)
	}

	return fmt.Errorf("unsupported package type: %s", packageType)
}

func reviewSnapPackage() error {
	env, err := getEnv()
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	env["WORKDIR"] = cwd
	return sh.RunWithV(env, "ci/review_snap.sh")
}

// Deb package for the host architecture
func (Build) Deb() error {
	return buildPackage(packageTypeDeb, "")
}

// Rpm package for the host architecture
func (Build) Rpm() error {
	return buildPackage(packageTypeRPM, "")
}

// Snap package for the host architecture
func (Build) Snap() error {
	return buildPackage(packageTypeSnap, "")
}

func buildPackageDocker(ctx context.Context, packageType string, buildFlags string) error {
	env, err := getEnv()
	if err != nil {
		return err
	}
	mg.Deps(Build.Data)
	mg.Deps(mg.F(buildBinariesDocker, buildFlags))
	mg.Deps(Build.NoticesDocker)

	// do not build openvpn dependency if it already exists
	if !internal.FileExists(fmt.Sprintf("./bin/deps/openvpn/current/%s/openvpn", env["ARCH"])) {
		mg.Deps(Build.OpenvpnDocker)
	}

	env["WORKDIR"] = dockerWorkDir
	env["ENVIRONMENT"] = string(internal.Development)
	env["PACKAGE"] = devPackageType
	// TODO (LVPN-9228) remove usage of ENABLE_GUI_BUILD variable, once the way of building is unified
	env["ENABLE_GUI_BUILD"] = "1"
	if env["MOUNT_ROOT_GIT"] == "1" {
		newWorkdir := dockerWorkDir + "/app"
		scriptPathPrefix = newWorkdir
		env["WORKDIR"] = newWorkdir
		env["GIT_ROOT"] = dockerWorkDir
	}
	switch packageType {
	case packageTypeSnap:
		env["DOCKER_ENV"] = "1"
		if err := RunDockerWithSettings(
			ctx,
			env,
			imageSnapPackager,
			[]string{scriptPathPrefix + "/ci/build_snap.sh"},
			DockerSettings{Privileged: true, WorkDir: env["WORKDIR"]},
		); err != nil {
			return err
		}
		return reviewSnapPackage()
	case packageTypeDeb, packageTypeRPM:
		return RunDocker(
			ctx,
			env,
			imageBuilder,
			[]string{scriptPathPrefix + "/ci/nfpm/build_packages_resources.sh", packageType},
			env["WORKDIR"],
		)
	}

	return fmt.Errorf("unsupported package type: %s", packageType)
}

// DebDocker package using Docker builder
func (Build) DebDocker(ctx context.Context) error {
	return buildPackageDocker(ctx, packageTypeDeb, "")
}

// RpmDocker package using Docker builder
func (Build) RpmDocker(ctx context.Context) error {
	return buildPackageDocker(ctx, packageTypeRPM, "")
}

// SnapDocker package using Docker builder
func (Build) SnapDocker(ctx context.Context) error {
	return buildPackageDocker(ctx, packageTypeSnap, "")
}

func buildBinaries(buildFlags string) error {
	if err := installHookIfNordsec(); err != nil {
		return err
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	env, err := getEnv()
	if err != nil {
		return err
	}

	if strings.Contains(env["FEATURES"], "internal") {
		mg.Deps(Download)
	} else {
		mg.Deps(Build.Rust)
	}

	env["WORKDIR"] = cwd
	env["PACKAGE"] = devPackageType
	env["ENVIRONMENT"] = string(internal.Development)
	env["BUILD_FLAGS"] = buildFlags

	return sh.RunWith(env, "ci/compile.sh")
}

// Binaries from cmd/* for the host architecture
func (Build) Binaries() error {
	return buildBinaries("")
}

func buildBinariesDocker(ctx context.Context, buildFlags string) error {
	if err := installHookIfNordsec(); err != nil {
		return err
	}

	env, err := getEnv()
	if err != nil {
		return err
	}

	if strings.Contains(env["FEATURES"], "internal") {
		mg.Deps(Download)
	} else {
		mg.Deps(Build.RustDocker)
	}

	env["WORKDIR"] = dockerWorkDir
	env["ENVIRONMENT"] = string(internal.Development)
	env["PACKAGE"] = devPackageType
	env["BUILD_FLAGS"] = buildFlags
	if env["MOUNT_ROOT_GIT"] == "1" {
		newWorkdir := dockerWorkDir + "/app"
		scriptPathPrefix = newWorkdir
		env["WORKDIR"] = newWorkdir
	}

	// build core part
	if err = RunDocker(
		ctx,
		env,
		imageBuilder,
		[]string{scriptPathPrefix + "/ci/compile.sh"},
		env["WORKDIR"],
	); err != nil {
		return fmt.Errorf("error while compiling core: %w", err)
	}

	// build GUI binaries
	return buildGuiBinariesInDocker(ctx, buildFlags)
}

func buildGuiBinariesInDocker(ctx context.Context, buildFlags string) error {
	if err := installHookIfNordsec(); err != nil {
		return err
	}

	env, err := getEnv()
	if err != nil {
		return err
	}

	if strings.Contains(env["FEATURES"], "internal") {
		mg.Deps(Download)
	} else {
		mg.Deps(Build.RustDocker)
	}

	env["WORKDIR"] = dockerWorkDir
	env["ENVIRONMENT"] = string(internal.Development)
	env["PACKAGE"] = devPackageType
	env["BUILD_FLAGS"] = buildFlags
	if env["MOUNT_ROOT_GIT"] == "1" {
		newWorkdir := dockerWorkDir + "/app"
		guiDockerWorkDir = newWorkdir + "/gui"
		scriptPathPrefix = guiDockerWorkDir
		env["WORKDIR"] = newWorkdir
	}

	// build GUI binaries
	return RunDocker(
		ctx,
		env,
		imageGUIFlutter,
		[]string{scriptPathPrefix + "/scripts/build_application.sh", "release"},
		guiDockerWorkDir,
	)
}

// Builds all binaries using Docker builder
func (Build) BinariesDocker(ctx context.Context) error {
	return buildBinariesDocker(ctx, "")
}

// Builds GUI binaries using Docker builder
func (Build) GuiBinariesDocker(ctx context.Context) error {
	return buildGuiBinariesInDocker(ctx, "")
}

// Builds Openvpn binaries for the host architecture
func (Build) Openvpn(ctx context.Context) error {
	mg.Deps(DownloadOpenvpn)

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	env, err := getEnv()
	if err != nil {
		return err
	}

	env["WORKDIR"] = cwd

	return sh.RunWith(env, "ci/openvpn/build.sh")
}

// Openvpn binaries for the host architecture
func (Build) OpenvpnDocker(ctx context.Context) error {
	mg.Deps(DownloadOpenvpn)

	env, err := getEnv()
	if err != nil {
		return err
	}

	env["WORKDIR"] = dockerWorkDir
	if env["MOUNT_ROOT_GIT"] == "1" {
		newWorkdir := dockerWorkDir + "/app"
		scriptPathPrefix = newWorkdir
		env["WORKDIR"] = newWorkdir
	}
	return RunDockerWithSettings(
		ctx,
		env,
		imageBuilder,
		[]string{"sh", "-c", fmt.Sprintf("%s/ci/openvpn/fix_dependencies.sh; %s/ci/openvpn/build.sh", scriptPathPrefix, scriptPathPrefix)},
		DockerSettings{Privileged: true, WorkDir: env["WORKDIR"]},
	)
}

// Rust dependencies for the host architecture
func (Build) Rust(ctx context.Context) error {
	env, err := getEnv()
	if err != nil {
		return err
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	env["WORKDIR"] = cwd
	features, ok := env["FEATURES"]
	if !ok {
		features = "telio drop"
	}

	if strings.Contains(features, "telio") {
		if err := sh.RunWith(env, "ci/build_libtelio.sh"); err != nil {
			return err
		}
	}
	if strings.Contains(features, "drop") {
		if err := sh.RunWith(env, "ci/build_libdrop.sh"); err != nil {
			return err
		}
	}
	return nil
}

// Builds rust dependencies using Docker builder
func (Build) RustDocker(ctx context.Context) error {
	env, err := getEnv()
	if err != nil {
		return err
	}

	// build only for host architecture by default
	env["WORKDIR"] = dockerWorkDir
	if env["MOUNT_ROOT_GIT"] == "1" {
		newWorkdir := dockerWorkDir + "/app"
		scriptPathPrefix = newWorkdir
		env["WORKDIR"] = newWorkdir
	}
	features, ok := env["FEATURES"]
	if !ok {
		features = "telio drop"
	}

	if strings.Contains(features, "telio") {
		if err := RunDocker(ctx, env, imageRuster, []string{scriptPathPrefix + "/ci/build_libtelio.sh"}, env["WORKDIR"]); err != nil {
			return err
		}
	}
	if strings.Contains(features, "drop") {
		if err := RunDocker(ctx, env, imageRuster, []string{scriptPathPrefix + "/ci/build_libdrop.sh"}, env["WORKDIR"]); err != nil {
			return err
		}
	}

	return nil
}

// Generate Protobuf from protobuf/* definitions using Docker builder
func (Generate) ProtobufDocker(ctx context.Context) error {
	env, err := getEnv()
	if err != nil {
		return err
	}
	if env["MOUNT_ROOT_GIT"] == "1" {
		newWorkdir := dockerWorkDir + "/app"
		scriptPathPrefix = newWorkdir
		env["WORKDIR"] = newWorkdir
	}

	return RunDocker(
		ctx,
		env,
		imageProtobufGenerator,
		[]string{scriptPathPrefix + "/ci/generate_protobuf.sh"},
		env["WORKDIR"],
	)
}

// run unit tests
func (Test) Go() error {
	if err := sh.Rm("coverage.txt"); err != nil {
		return err
	}

	env, err := getEnv()
	if err != nil {
		return err
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	env["WORKDIR"] = cwd

	return sh.RunWithV(env, "ci/test.sh")
}

// run cgo tests
func (Test) CgoDocker(ctx context.Context) error {
	mg.Deps(Download)
	if err := sh.Rm("coverage.txt"); err != nil {
		return err
	}

	env, err := getEnv()
	if err != nil {
		return err
	}
	env["WORKDIR"] = dockerWorkDir
	env["ENVIRONMENT"] = string(internal.Development)
	if env["MOUNT_ROOT_GIT"] == "1" {
		newWorkdir := dockerWorkDir + "/app"
		scriptPathPrefix = newWorkdir
		env["WORKDIR"] = newWorkdir
	}
	if v := os.Getenv(golden.UpdateGoldenFilesEnvVar); v != "" {
		env[golden.UpdateGoldenFilesEnvVar] = v
	}

	return RunDockerWithSettings(
		ctx,
		env,
		imageBuilder,
		[]string{scriptPathPrefix + "/ci/test.sh", "full"},
		DockerSettings{Privileged: true, WorkDir: env["WORKDIR"]},
	)
}

// Gosec run security scan on the host
func (Test) Gosec() error {
	mg.Deps(Install.Gosec)
	return sh.Run("gosec", "-quiet", "-exclude-dir=third-party", "./...")
}

// Hardening test ELF binaries
func (Test) Hardening(ctx context.Context) error {
	env, err := getEnv()
	if err != nil {
		return err
	}
	env["WORKDIR"] = dockerWorkDir
	if env["MOUNT_ROOT_GIT"] == "1" {
		env["WORKDIR"] = dockerWorkDir + "/app"
	}

	return RunDocker(
		ctx,
		env,
		imageScanner,
		[]string{"ci/hardening.sh"},
		env["WORKDIR"],
	)
}

// Run QA tests (arguments: {testGroup} {testPattern})
func (Test) QA(ctx context.Context, testGroup, testPattern string) error {
	mg.Deps(mg.F(buildPackage, packageTypeDeb, "-cover"))
	return qa(ctx, testGroup, testPattern)
}

// Build the snap application and run the QA tests (arguments: {testGroup} {testPattern})
func (Test) QASnap(ctx context.Context, testGroup, testPattern string) error {
	mg.Deps(mg.F(buildPackageDocker, packageTypeSnap, "-cover"))
	return qaSnap(ctx, testGroup, testPattern)
}

// Run QA tests, without building the application (arguments: {testGroup} {testPattern})
func (Test) QASnapFast(ctx context.Context, testGroup, testPattern string) error {
	return qaSnap(ctx, testGroup, testPattern)
}

// Build the snap application and run the QA tests in a VM (arguments: {testGroup} {testPattern})
func (t Test) QASnapVM(ctx context.Context, testGroup, testPattern string) error {
	mg.Deps(mg.F(buildPackageDocker, packageTypeSnap, "-cover"))
	return t.QASnapVMFast(ctx, testGroup, testPattern)
}

// Run QA tests in VM, without building the application (arguments: {testGroup} {testPattern})
func (Test) QASnapVMFast(ctx context.Context, testGroup, testPattern string) error {
	return RunInVM("ci/test_snap.sh", testGroup, testPattern)
}

// Run QA tests in Docker container (arguments: {testGroup} {testPattern})
func (Test) QADocker(ctx context.Context, testGroup, testPattern string) error {
	mg.Deps(mg.F(buildPackageDocker, packageTypeDeb, "-cover"))
	return qaDocker(ctx, testGroup, testPattern)
}

// Run QA tests in Docker container, builds the package locally and skips the build if it is already
// present in the package directory (arguments: {testGroup} {testPattern})
func (Test) QADockerFast(ctx context.Context, testGroup, testPattern string) error {
	debPath := fmt.Sprintf("dist/app/deb/nordvpn_*%s.deb", build.Default.GOARCH)
	matches, err := filepath.Glob(debPath)

	if len(matches) == 0 || err != nil {
		mg.Deps(mg.F(buildPackage, packageTypeDeb, "-cover"))
	}

	return qaDocker(ctx, testGroup, testPattern)
}

// Codeql Runs CodeQL analysis using Docker container
func (Test) Codeql(ctx context.Context, language string) error {
	env, err := getEnv()
	if err != nil {
		return err
	}
	env["WORKDIR"] = dockerWorkDir
	if env["MOUNT_ROOT_GIT"] == "1" {
		env["WORKDIR"] = dockerWorkDir + "/app"
	}

	return RunDocker(
		ctx,
		env,
		imageCodeQL,
		[]string{"python3", "ci/test_codeql.py", "--language", language},
		env["WORKDIR"],
	)
}

func qaDocker(ctx context.Context, testGroup, testPattern string) (err error) {
	env, err := getEnv()
	if err != nil {
		return err
	}
	env["WORKDIR"] = dockerWorkDir
	env["QA_PEER_ADDRESS"] = qaPeerAddress
	if env["MOUNT_ROOT_GIT"] == "1" {
		newWorkdir := dockerWorkDir + "/app"
		scriptPathPrefix = newWorkdir
		env["WORKDIR"] = newWorkdir
	}

	_ = RemoveDockerNetwork(context.Background(), "qa") // Needed if job was killed
	networkID, err := CreateDockerNetwork(ctx, "qa")
	if err != nil {
		return fmt.Errorf("%w (while creating network)", err)
	}

	containerStoppedChan := make(chan any)

	ctx, cancel := context.WithCancel(ctx)
	defer func() {
		cancel()
		if err == nil {
			<-containerStoppedChan
		} else {
			fmt.Println(err)
		}
		time.Sleep(3 * time.Second)
		err = RemoveDockerNetwork(context.Background(), networkID)
		if err != nil {
			fmt.Println(err)
		}
	}()

	err = RunDockerWithSettings(ctx, env,
		imageQAPeer,
		[]string{},
		DockerSettings{Privileged: true, Daemonize: true, Network: networkID, DaemonizeStopChan: containerStoppedChan, WorkDir: dockerWorkDir},
	)
	if err != nil {
		return fmt.Errorf("%w (while starting qa-peer)", err)
	}

	return RunDockerWithSettings(ctx, env,
		imageTester,
		[]string{scriptPathPrefix + "/ci/test_deb.sh", testGroup, testPattern},
		DockerSettings{Privileged: true, Network: networkID, WorkDir: env["WORKDIR"]},
	)
}

func qa(_ context.Context, testGroup, testPattern string) error {
	env, err := getEnv()
	if err != nil {
		return err
	}
	env["QA_PEER_ADDRESS"] = qaPeerAddress

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	env["WORKDIR"] = cwd

	return sh.RunWith(env, "ci/test_deb.sh", testGroup, testPattern)
}

func qaSnap(_ context.Context, testGroup, testPattern string) error {
	env, err := getEnv()
	if err != nil {
		return err
	}
	env["QA_PEER_ADDRESS"] = qaPeerAddress

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	env["WORKDIR"] = cwd

	return sh.RunWith(env, "ci/test_snap.sh", testGroup, testPattern)
}

// Performs linter check against Go codebase
func (Test) Lint() error {
	golangciLintPath, err := ensureGolangciLint()
	if err != nil {
		return err
	}

	mod, err := sh.Output("go", "list", "-m")
	if err != nil {
		return fmt.Errorf("getting module path: %w", err)
	}

	out, err := sh.Output("go", "list", "-e", "./...")
	if err != nil {
		return fmt.Errorf("listing packages for lint: %w", err)
	}

	// filter "third-party" packages here rather than via golangci-lint's "exclusion_paths"
	// because those only run after loading packages and can't suppress errors.
	mod = strings.TrimSpace(mod) + "/"
	var pkgs []string
	for _, pkg := range strings.Fields(out) {
		if strings.Contains(pkg, "/third-party/") {
			continue
		}
		// add as a relative path
		pkgs = append(pkgs, "./"+strings.TrimPrefix(pkg, mod))
	}

	if len(pkgs) == 0 {
		return fmt.Errorf("go list returned no packages to lint")
	}

	args := append([]string{"run", "-v", "--config=.golangci-lint.yml"}, pkgs...)
	return sh.RunV(golangciLintPath, args...)
}

// Binaries to their respective locations and restart
// the daemon along the way
func (Install) Binaries() error {
	mg.Deps(Build.Binaries)
	systemctl := sh.RunCmd("sudo", "systemctl")
	if err := systemctl("stop", "nordvpnd"); err != nil {
		return err
	}

	cp := sh.RunCmd("sudo", "cp", "--preserve")
	nordvpnDst, err := sh.Output("which", "nordvpn")
	if err != nil {
		nordvpnDst = "/usr/bin/nordvpn"
	}

	nordvpnSrc := fmt.Sprintf("bin/%s/nordvpn", build.Default.GOARCH)
	if err := cp(nordvpnSrc, nordvpnDst); err != nil {
		return err
	}

	nordvpndDst, err := sh.Output("which", "nordvpnd")
	if err != nil {
		nordvpndDst = "/usr/sbin/nordvpnd"
	}

	nordvpndSrc := fmt.Sprintf("bin/%s/nordvpnd", build.Default.GOARCH)
	if err := cp(nordvpndSrc, nordvpndDst); err != nil {
		return err
	}

	filesharedSrc := fmt.Sprintf("bin/%s/%s", build.Default.GOARCH, internal.Fileshare)
	if err := cp(filesharedSrc, internal.FileshareBinaryPath); err != nil {
		return err
	}

	norduserSrc := fmt.Sprintf("bin/%s/%s", build.Default.GOARCH, internal.Norduserd)
	if err := cp(norduserSrc, internal.NorduserdBinaryPath); err != nil {
		return err
	}

	libSrcDir := fmt.Sprintf("bin/deps/lib/current/%s", build.Default.GOARCH)
	libs, _ := filepath.Glob(filepath.Join(libSrcDir, "*.so"))
	for _, lib := range libs {
		dst := filepath.Join(internal.AppDataPathStatic, filepath.Base(lib))
		if err := cp(lib, dst); err != nil {
			return err
		}
	}
	if len(libs) > 0 {
		if err := sh.Run("sudo", "ldconfig"); err != nil {
			return err
		}
	}

	ovpnSrc := fmt.Sprintf("bin/deps/openvpn/current/%s/openvpn", build.Default.GOARCH)
	if internal.FileExists(ovpnSrc) {
		dst := filepath.Join(internal.AppDataPathStatic, "openvpn")
		if err := cp(ovpnSrc, dst); err != nil {
			return err
		}
	}

	return systemctl("start", "nordvpnd")
}

// Gosec source code scanner to ~/go/bin
func (Install) Gosec() error {
	installPath := build.Default.GOPATH + "/bin"
	if internal.FileExists(installPath + "/gosec") {
		return nil
	}

	file, err := os.CreateTemp("", "gosec")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())

	script, err := sh.Output(
		"curl",
		"-sfL",
		"https://raw.githubusercontent.com/securego/gosec/master/install.sh",
	)
	if err != nil {
		return err
	}

	if _, err := file.Write([]byte(script)); err != nil {
		return err
	}

	if err := file.Close(); err != nil {
		return err
	}

	return sh.RunV("sh", file.Name(), "-b", installPath, "v2.12.0")
}

// Docker builds and runs nordvpn app in Docker container
func (Run) Docker() error {
	mg.Deps(Build.DebDocker)
	return docker()
}

// DockerFast builds and runs nordvpn app in Docker container
func (Run) DockerFast() error {
	debPath := fmt.Sprintf("dist/app/deb/nordvpn_*%s.deb", build.Default.GOARCH)
	matches, err := filepath.Glob(debPath)
	if len(matches) == 0 || err != nil {
		mg.Deps(Build.Deb)
	}

	return docker()
}

func docker() error {
	tag := "mage-nordvpn"
	err := BuildDocker("ci/docker/nordvpn/Dockerfile.dev", tag)
	if err != nil {
		return err
	}

	env, err := getEnv()
	if err != nil {
		return err
	}

	token, err := getDefaultLoginToken([]byte(env["NA_TESTS_CREDENTIALS"]))
	if err != nil {
		return err
	}

	// RunDocker has problems with allowing interactivity, so running it this way
	// #nosec G204 -- used only during development/testing
	cmd := exec.Command(
		"docker",
		"run",
		"-e",
		"NORDVPN_LOGIN_TOKEN="+token,
		"--cap-add=NET_ADMIN",
		"-it",
		"--rm",
		tag,
	)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func getDefaultLoginToken(testsCredentials []byte) (string, error) {
	type credentials struct {
		Token string `json:"token"`
	}
	var c map[string]credentials
	err := json.Unmarshal(testsCredentials, &c)
	if err != nil {
		return "", fmt.Errorf("parsing tests credentials: %w", err)
	}
	return c["default"].Token, nil
}
