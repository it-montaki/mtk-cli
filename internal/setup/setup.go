// Package setup installs the host tools a new machine is missing, clones the
// Montaki repositories, and runs the setup commands those repositories already
// document. It does not invent third-party secrets.
package setup

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/it-montaki/mtk-cli/internal/catalog"
	"github.com/it-montaki/mtk-cli/internal/envfile"
	"github.com/it-montaki/mtk-cli/internal/fake"
	"github.com/it-montaki/mtk-cli/internal/run"
	"github.com/it-montaki/mtk-cli/internal/toolchain"
)

const (
	ExitOK       = 0
	ExitFailed   = 1
	ExitDocker   = 2
	ExitAuth     = 3
	ExitFirebase = 4
)

type Options struct {
	Workspace string
	Home      string
	GOOS      string
	GOARCH    string
	Stdout    io.Writer
	Sleep     func(time.Duration)
	Runner    run.Runner
	// Verify checks a downloaded archive. Tests replace it; the default is SHA-256.
	Verify func(path, sum string) error
	// GitDirs are extra directories searched for git.exe after a Windows install.
	GitDirs []string
}

type Result struct {
	Code   int
	Report string
}

func Run(ctx context.Context, opts Options) Result {
	opts = withDefaults(opts)
	s := &state{ctx: ctx, opts: opts, out: opts.Stdout}
	if err := s.prepare(); err != nil {
		return s.fail(err)
	}
	if err := s.tools(); err != nil {
		return s.fail(err)
	}
	mode, err := s.auth()
	if err != nil {
		return Result{Code: ExitAuth, Report: err.Error()}
	}
	if err := s.repositories(mode); err != nil {
		return s.fail(err)
	}
	if err := s.dependencies(); err != nil {
		return s.fail(err)
	}
	firebase, err := s.environments()
	if err != nil {
		return s.fail(err)
	}
	if err := s.postgres(); err != nil {
		switch err.(type) {
		case dockerMissing, windowsContainers:
			return Result{Code: ExitDocker, Report: err.Error()}
		default:
			return s.fail(err)
		}
	}
	if firebase {
		return Result{Code: ExitFirebase, Report: firebaseReport}
	}
	return Result{Code: ExitOK, Report: readyReport()}
}

const firebaseReport = `Setup finished through Postgres, migrations, and seed.
A person still has to paste one value before the API process can boot:
- montaki-api/.env FIREBASE_CREDENTIALS must be a Firebase service-account JSON, or the example placeholder so setup can point FIREBASE_AUTH_EMULATOR_HOST at the local fake.
Do not invent a service account.`

func readyReport() string {
	return fmt.Sprintf(`Setup finished.
Put the installed Node on PATH before the next commands.
macOS and Linux: export PATH="$HOME/.mtk/node/bin:$HOME/.mtk/bin:$PATH"
Windows PowerShell: $env:Path = "$env:USERPROFILE\.mtk\node;$env:USERPROFILE\.mtk\bin;" + $env:Path
Start local fakes in another terminal and leave that command running:
  mtk fake up
Start the API from montaki-api with: npm run start:dev
Pass: curl -fsS http://localhost:3000/health
When TWILIO_API_BASE_URL is %s, the local code is %s.
When FIREBASE_AUTH_EMULATOR_HOST is %s, Firebase Auth admin uses project %s.
Payments use the Asaas sandbox when PAYMENT_PROVIDER is asaas. Paste PAYMENT_PROVIDER_API_KEY when it is still the example placeholder.
Postgres is localhost:5432. The API listens on PORT in .env, default 3000.`,
		fake.TwilioBaseURL, fake.LocalOTP, fake.FirebaseHost, fake.FirebaseProject)
}

const dockerReport = `Docker is not available, so Postgres was not started.
Install Docker, then run mtk setup again:
- macOS and Windows: https://docs.docker.com/get-docker/
- Linux: https://docs.docker.com/engine/install/ and the Compose plugin https://docs.docker.com/compose/install/linux/`

type dockerMissing struct{}

func (dockerMissing) Error() string { return dockerReport }

const windowsContainersReport = `Docker is running Windows containers, so Postgres was not started.
Switch Docker Desktop to Linux containers, then run mtk setup again.
https://docs.docker.com/desktop/setup/install/windows-install/`

type windowsContainers struct{}

func (windowsContainers) Error() string { return windowsContainersReport }

type state struct {
	ctx       context.Context
	opts      Options
	out       io.Writer
	env       []string
	nodeBin   string
	gh        string
	extraPath string
}

func withDefaults(opts Options) Options {
	if opts.GOOS == "" {
		opts.GOOS = runtime.GOOS
	}
	if opts.GOARCH == "" {
		opts.GOARCH = runtime.GOARCH
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Sleep == nil {
		opts.Sleep = time.Sleep
	}
	if opts.Runner == nil {
		opts.Runner = run.Host{}
	}
	if opts.Home == "" {
		home, err := os.UserHomeDir()
		if err == nil {
			opts.Home = filepath.Join(home, ".mtk")
		}
	}
	if opts.Workspace == "" {
		opts.Workspace = "."
	}
	if abs, err := filepath.Abs(opts.Workspace); err == nil {
		opts.Workspace = abs
	}
	return opts
}

func (s *state) prepare() error {
	if err := os.MkdirAll(s.opts.Workspace, 0o755); err != nil {
		return err
	}
	return os.MkdirAll(filepath.Join(s.opts.Home, "bin"), 0o755)
}

func (s *state) tools() error {
	if err := s.ensureGit(); err != nil {
		return err
	}
	bin, err := s.ensureNode()
	if err != nil {
		return err
	}
	s.nodeBin = bin
	gh, err := s.ensureGh()
	if err != nil {
		return err
	}
	s.gh = gh
	path := bin + string(os.PathListSeparator) + filepath.Dir(gh) + string(os.PathListSeparator) + os.Getenv("PATH")
	if s.extraPath != "" {
		path = s.extraPath + string(os.PathListSeparator) + path
	}
	s.env = []string{"PATH=" + path, "GIT_TERMINAL_PROMPT=0", "DEBIAN_FRONTEND=noninteractive"}
	return nil
}

func (s *state) ensureGit() error {
	if _, err := s.opts.Runner.LookPath("git"); err == nil {
		fmt.Fprintln(s.out, "git: already installed")
		return nil
	}
	switch s.opts.GOOS {
	case "linux":
		return s.installGitLinux()
	case "darwin":
		_ = s.opts.Runner.Run(s.ctx, "", nil, "xcode-select", "--install")
		return fmt.Errorf("git is not installed. Finish the dialog that just opened, then run mtk setup again. https://git-scm.com/downloads")
	case "windows":
		if err := s.opts.Runner.Run(s.ctx, "", nil, "winget", "install", "--id", "Git.Git", "-e", "--source", "winget", "--accept-package-agreements", "--accept-source-agreements"); err != nil {
			return fmt.Errorf("git is not installed. Install it from https://git-scm.com/downloads and run mtk setup again: %w", err)
		}
		dir, err := s.windowsGitDir()
		if err != nil {
			return err
		}
		s.extraPath = dir
		fmt.Fprintln(s.out, "git: installed")
		return nil
	default:
		return fmt.Errorf("git is not installed and %s has no installer in mtk", s.opts.GOOS)
	}
}

func (s *state) windowsGitDir() (string, error) {
	candidates := append([]string{}, s.opts.GitDirs...)
	candidates = append(candidates,
		`C:\Program Files\Git\cmd`,
		`C:\Program Files (x86)\Git\cmd`,
	)
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		candidates = append(candidates, filepath.Join(local, "Programs", "Git", "cmd"))
	}
	for _, dir := range candidates {
		if _, err := os.Stat(filepath.Join(dir, "git.exe")); err == nil {
			return dir, nil
		}
	}
	return "", fmt.Errorf("git was installed but git.exe is not on PATH. Open a new terminal and run mtk setup again. https://git-scm.com/downloads")
}

func (s *state) installGitLinux() error {
	if _, err := s.opts.Runner.LookPath("apt-get"); err != nil {
		return fmt.Errorf("git is not installed and apt-get is not available. Install git and run mtk setup again. https://git-scm.com/downloads")
	}
	packages := []string{"apt-get", "install", "-y", "git", "ca-certificates", "python3", "make", "g++"}
	name, args := s.rootCommand("apt-get", "update")
	if err := s.opts.Runner.Run(s.ctx, "", s.env, name, args...); err != nil {
		return fmt.Errorf("could not install git. Run: sudo apt-get update && sudo apt-get install -y git ca-certificates python3 make g++")
	}
	name, args = s.rootCommand(packages[0], packages[1:]...)
	if err := s.opts.Runner.Run(s.ctx, "", s.env, name, args...); err != nil {
		return fmt.Errorf("could not install git. Run: sudo apt-get update && sudo apt-get install -y git ca-certificates python3 make g++")
	}
	if _, err := s.opts.Runner.LookPath("git"); err != nil {
		return fmt.Errorf("git is still not on PATH after installation")
	}
	fmt.Fprintln(s.out, "git: installed")
	return nil
}

func (s *state) rootCommand(name string, args ...string) (string, []string) {
	if s.opts.GOOS != "windows" && os.Geteuid() == 0 {
		return name, args
	}
	if _, err := s.opts.Runner.LookPath("sudo"); err == nil {
		return "sudo", append([]string{"-n", name}, args...)
	}
	return name, args
}

func (s *state) ensureNode() (string, error) {
	asset, err := toolchain.Node(s.opts.GOOS, s.opts.GOARCH)
	if err != nil {
		return "", err
	}
	bin := nodeBin(s.opts.Home, s.opts.GOOS)
	node := filepath.Join(bin, nodeBinary(s.opts.GOOS))
	if version, err := s.opts.Runner.Output(s.ctx, "", nil, node, "-v"); err == nil && toolchain.NodeAccepts(version) {
		fmt.Fprintf(s.out, "node: %s\n", strings.TrimSpace(version))
		return bin, nil
	}
	archive := filepath.Join(s.opts.Home, "cache", asset.Name)
	if err := s.download(asset, archive); err != nil {
		return "", err
	}
	unpack := filepath.Join(s.opts.Home, "node-unpack")
	if err := os.RemoveAll(unpack); err != nil {
		return "", err
	}
	if err := toolchain.Extract(archive, unpack); err != nil {
		return "", err
	}
	root, err := toolchain.SingleRoot(unpack)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(s.opts.Home, "node")
	if err := os.RemoveAll(dest); err != nil {
		return "", err
	}
	if err := os.Rename(root, dest); err != nil {
		return "", err
	}
	version, err := s.opts.Runner.Output(s.ctx, "", nil, filepath.Join(nodeBin(s.opts.Home, s.opts.GOOS), nodeBinary(s.opts.GOOS)), "-v")
	if err != nil {
		return "", fmt.Errorf("node was installed but did not run: %w", err)
	}
	if !toolchain.NodeAccepts(version) {
		return "", fmt.Errorf("installed node %s is older than 22.24", strings.TrimSpace(version))
	}
	fmt.Fprintf(s.out, "node: installed %s\n", strings.TrimSpace(version))
	return nodeBin(s.opts.Home, s.opts.GOOS), nil
}

func (s *state) ensureGh() (string, error) {
	asset, err := toolchain.Gh(s.opts.GOOS, s.opts.GOARCH)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(s.opts.Home, "bin", ghBinary(s.opts.GOOS))
	if version, err := s.opts.Runner.Output(s.ctx, "", nil, dest, "--version"); err == nil && strings.Contains(version, toolchain.GhVersion) {
		fmt.Fprintf(s.out, "gh: %s\n", strings.TrimSpace(version))
		return dest, nil
	}
	archive := filepath.Join(s.opts.Home, "cache", asset.Name)
	if err := s.download(asset, archive); err != nil {
		return "", err
	}
	unpack := filepath.Join(s.opts.Home, "gh-unpack")
	if err := os.RemoveAll(unpack); err != nil {
		return "", err
	}
	if err := toolchain.Extract(archive, unpack); err != nil {
		return "", err
	}
	found, err := toolchain.FindBinary(unpack, ghBinary(s.opts.GOOS))
	if err != nil {
		return "", err
	}
	if err := copyFile(found, dest, 0o755); err != nil {
		return "", err
	}
	fmt.Fprintf(s.out, "gh: installed %s\n", toolchain.GhVersion)
	return dest, nil
}

func (s *state) download(asset toolchain.Asset, dest string) error {
	if s.verify(dest, asset.SHA256) == nil {
		return nil
	}
	fmt.Fprintf(s.out, "download: %s\n", asset.Name)
	if err := s.opts.Runner.Download(s.ctx, asset.URL, dest); err != nil {
		return err
	}
	if err := s.verify(dest, asset.SHA256); err != nil {
		os.Remove(dest)
		return err
	}
	return nil
}

func (s *state) verify(path, sum string) error {
	if s.opts.Verify != nil {
		return s.opts.Verify(path, sum)
	}
	return toolchain.VerifySHA256(path, sum)
}

func (s *state) auth() (string, error) {
	if err := s.opts.Runner.Run(s.ctx, "", s.env, s.gh, "auth", "status", "--hostname", "github.com"); err == nil {
		fmt.Fprintln(s.out, "github: authenticated")
		return "gh", nil
	}
	out, _ := s.opts.Runner.Output(s.ctx, "", s.env, "ssh", "-o", "BatchMode=yes", "-T", "git@github.com")
	if strings.Contains(out, "successfully authenticated") {
		fmt.Fprintln(s.out, "github: authenticated with SSH")
		return "ssh", nil
	}
	fmt.Fprintln(s.out, "github: login required")
	if err := s.opts.Runner.Run(s.ctx, "", s.env, s.gh, "auth", "login", "--hostname", "github.com", "--git-protocol", "https", "--web"); err != nil {
		return "", fmt.Errorf("GitHub login did not finish. Open the link mtk printed, enter the code, and run mtk setup again")
	}
	fmt.Fprintln(s.out, "github: authenticated")
	return "gh", nil
}

func (s *state) repositories(mode string) error {
	for _, repo := range catalog.Repos() {
		dest := filepath.Join(s.opts.Workspace, repo.Name)
		if _, err := os.Stat(filepath.Join(dest, ".git")); err == nil {
			fmt.Fprintf(s.out, "clone: %s already present, current branch left as it is\n", repo.Name)
			continue
		}
		if _, err := os.Stat(dest); err == nil {
			return fmt.Errorf("%s exists and is not a git checkout. Move it aside and run mtk setup again", dest)
		}
		fmt.Fprintf(s.out, "clone: %s (%s)\n", repo.Name, repo.Branch)
		if mode == "ssh" {
			remote := "git@github.com:" + catalog.Org + "/" + repo.Name + ".git"
			if err := s.opts.Runner.Run(s.ctx, s.opts.Workspace, s.env, "git", "clone", "--branch", repo.Branch, "--single-branch", remote, dest); err != nil {
				return fmt.Errorf("clone %s: %w", repo.Name, err)
			}
			continue
		}
		if err := s.opts.Runner.Run(s.ctx, s.opts.Workspace, s.env, s.gh, "repo", "clone", catalog.Org+"/"+repo.Name, dest, "--", "--branch", repo.Branch, "--single-branch"); err != nil {
			return fmt.Errorf("clone %s: %w", repo.Name, err)
		}
	}
	return nil
}

func (s *state) dependencies() error {
	for _, repo := range catalog.Repos() {
		dir := filepath.Join(s.opts.Workspace, repo.Name)
		switch repo.Install {
		case catalog.InstallNpmCI:
			fmt.Fprintf(s.out, "deps: npm ci in %s\n", repo.Name)
			if err := s.npm(dir, "ci"); err != nil {
				return err
			}
		case catalog.InstallNpm:
			fmt.Fprintf(s.out, "deps: npm install in %s\n", repo.Name)
			if err := s.npm(dir, "install"); err != nil {
				return err
			}
		case catalog.InstallYarnFrozen:
			fmt.Fprintf(s.out, "deps: yarn install --frozen-lockfile in %s\n", repo.Name)
			npx := filepath.Join(s.nodeBin, npxName(s.opts.GOOS))
			if err := s.opts.Runner.Run(s.ctx, dir, s.env, npx, "--yes", "yarn@1.22.22", "install", "--frozen-lockfile"); err != nil {
				return fmt.Errorf("yarn install in %s: %w", repo.Name, err)
			}
		}
	}
	return nil
}

func (s *state) environments() (bool, error) {
	blocks := false
	for _, repo := range catalog.Repos() {
		if !repo.EnvExample {
			continue
		}
		dir := filepath.Join(s.opts.Workspace, repo.Name)
		result, err := envfile.Prepare(dir)
		if err != nil {
			return false, err
		}
		if result.Wrote {
			fmt.Fprintf(s.out, "env: wrote %s/.env\n", repo.Name)
		} else {
			fmt.Fprintf(s.out, "env: kept %s/.env\n", repo.Name)
		}
		for _, note := range result.Notes {
			fmt.Fprintf(s.out, "env: %s\n", note)
		}
		if repo.Name == "montaki-api" && result.FirebaseBlocksBoot {
			blocks = true
		}
	}
	return blocks, nil
}

func (s *state) postgres() error {
	if _, err := s.opts.Runner.LookPath("docker"); err != nil {
		return dockerMissing{}
	}
	if err := s.opts.Runner.Run(s.ctx, "", s.env, "docker", "compose", "version"); err != nil {
		return dockerMissing{}
	}
	out, err := s.opts.Runner.Output(s.ctx, "", s.env, "docker", "info", "--format", "{{.OSType}}")
	if err == nil && strings.TrimSpace(out) == "windows" {
		return windowsContainers{}
	}
	api := filepath.Join(s.opts.Workspace, "montaki-api")
	fmt.Fprintln(s.out, "postgres: docker compose up -d")
	if err := s.opts.Runner.Run(s.ctx, api, s.env, "docker", "compose", "up", "-d"); err != nil {
		return fmt.Errorf("docker compose up: %w", err)
	}
	if err := s.waitHealthy(); err != nil {
		return err
	}
	fmt.Fprintln(s.out, "postgres: montaki-api-db is healthy")
	fmt.Fprintln(s.out, "postgres: migration:run")
	if err := s.npm(api, "run", "migration:run"); err != nil {
		return err
	}
	fmt.Fprintln(s.out, "postgres: db:seed")
	if err := s.npm(api, "run", "db:seed"); err != nil {
		return err
	}
	return nil
}

func (s *state) npm(dir string, args ...string) error {
	bin := filepath.Join(s.nodeBin, npmName(s.opts.GOOS))
	if err := s.opts.Runner.Run(s.ctx, dir, s.env, bin, args...); err != nil {
		return fmt.Errorf("%s %s: %w", bin, strings.Join(args, " "), err)
	}
	return nil
}

func (s *state) waitHealthy() error {
	deadline := time.Now().Add(90 * time.Second)
	var last string
	for {
		out, err := s.opts.Runner.Output(s.ctx, "", s.env, "docker", "inspect", "--format", "{{.State.Health.Status}}", "montaki-api-db")
		last = strings.TrimSpace(out)
		if err == nil && last == "healthy" {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("montaki-api-db did not become healthy (last status: %s)", last)
		}
		s.opts.Sleep(2 * time.Second)
	}
}

func (s *state) fail(err error) Result {
	return Result{Code: ExitFailed, Report: err.Error()}
}

func nodeBin(home, goos string) string {
	if goos == "windows" {
		return filepath.Join(home, "node")
	}
	return filepath.Join(home, "node", "bin")
}

func nodeBinary(goos string) string {
	if goos == "windows" {
		return "node.exe"
	}
	return "node"
}

func ghBinary(goos string) string {
	if goos == "windows" {
		return "gh.exe"
	}
	return "gh"
}

func npmName(goos string) string {
	if goos == "windows" {
		return "npm.cmd"
	}
	return "npm"
}

func npxName(goos string) string {
	if goos == "windows" {
		return "npx.cmd"
	}
	return "npx"
}

func copyFile(src, dest string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
