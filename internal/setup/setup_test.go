package setup

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/it-montaki/mtk-cli/internal/envfile"
)

func TestSetupStopsOnFirebaseAfterPostgres(t *testing.T) {
	home := t.TempDir()
	workspace := t.TempDir()
	fake := &fakeRunner{look: map[string]bool{"git": true, "docker": true}}
	var out strings.Builder
	result := Run(context.Background(), Options{
		Workspace: workspace,
		Home:      home,
		GOOS:      "linux",
		GOARCH:    "arm64",
		Stdout:    &out,
		Sleep:     func(time.Duration) {},
		Runner:    fake,
		Verify:    verifyPresent,
	})
	if result.Code != ExitFirebase {
		t.Fatalf("code %d report %s\nlog:\n%s", result.Code, result.Report, out.String())
	}
	if !strings.Contains(result.Report, "FIREBASE_CREDENTIALS") {
		t.Fatal(result.Report)
	}
	joined := strings.Join(fake.cmds, "\n")
	for _, want := range []string{
		"npm ci",
		"yarn@1.22.22 install --frozen-lockfile",
		"docker compose up -d",
		"npm run migration:run",
		"npm run db:seed",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in\n%s", want, joined)
		}
	}
	envText, err := os.ReadFile(filepath.Join(workspace, "montaki-api", ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(envText), "replace-with-") || strings.Contains(string(envText), "BEGIN PRIVATE KEY") {
		t.Fatalf("env was not prepared correctly:\n%s", envText)
	}
	if !strings.Contains(string(envText), "your_auth_token_here") {
		t.Fatal("twilio placeholder was rewritten")
	}
	value, ok := envfileLookup(string(envText), "DOCUMENT_ENCRYPTION_KEY")
	if !ok || len(value) < 40 {
		t.Fatalf("document key: %q", value)
	}
}

func TestSetupReportsDockerWithoutMigrating(t *testing.T) {
	fake := &fakeRunner{look: map[string]bool{"git": true}}
	result := Run(context.Background(), Options{
		Workspace: t.TempDir(),
		Home:      t.TempDir(),
		GOOS:      "darwin",
		GOARCH:    "arm64",
		Stdout:    ioDiscard{},
		Sleep:     func(time.Duration) {},
		Runner:    fake,
		Verify:    verifyPresent,
	})
	if result.Code != ExitDocker {
		t.Fatalf("code %d %s", result.Code, result.Report)
	}
	if !strings.Contains(result.Report, "https://docs.docker.com/get-docker/") {
		t.Fatal(result.Report)
	}
	if strings.Contains(strings.Join(fake.cmds, "\n"), "migration:run") {
		t.Fatal("migrated without docker")
	}
}

func TestSetupStopsWhenLoginFails(t *testing.T) {
	fake := &fakeRunner{
		look:     map[string]bool{"git": true, "docker": true},
		failAuth: true,
	}
	result := Run(context.Background(), Options{
		Workspace: t.TempDir(),
		Home:      t.TempDir(),
		GOOS:      "linux",
		GOARCH:    "amd64",
		Stdout:    ioDiscard{},
		Sleep:     func(time.Duration) {},
		Runner:    fake,
		Verify:    verifyPresent,
	})
	if result.Code != ExitAuth {
		t.Fatalf("code %d %s", result.Code, result.Report)
	}
	for _, cmd := range fake.cmds {
		if strings.Contains(cmd, "repo clone") || strings.Contains(cmd, "git clone") {
			t.Fatalf("cloned without auth: %s", cmd)
		}
	}
}

func TestSetupInstallsGitOnLinux(t *testing.T) {
	fake := &fakeRunner{look: map[string]bool{"apt-get": true}, gitAfterApt: true}
	result := Run(context.Background(), Options{
		Workspace: t.TempDir(),
		Home:      t.TempDir(),
		GOOS:      "linux",
		GOARCH:    "amd64",
		Stdout:    ioDiscard{},
		Sleep:     func(time.Duration) {},
		Runner:    fake,
		Verify:    verifyPresent,
	})
	if result.Code == ExitFailed && strings.Contains(result.Report, "git") {
		t.Fatal(result.Report)
	}
	joined := strings.Join(fake.cmds, "\n")
	if !strings.Contains(joined, "apt-get install -y git ca-certificates python3 make g++") {
		t.Fatalf("git install missing:\n%s", joined)
	}
}

type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) { return len(p), nil }

type fakeRunner struct {
	look        map[string]bool
	cmds        []string
	nodeCalls   int
	ghCalls     int
	failAuth    bool
	gitAfterApt bool
}

func (f *fakeRunner) LookPath(file string) (string, error) {
	if f.look[file] {
		return "/usr/bin/" + file, nil
	}
	return "", fmt.Errorf("%s not found", file)
}

func (f *fakeRunner) Run(ctx context.Context, dir string, extra []string, name string, args ...string) error {
	line := name + " " + strings.Join(args, " ")
	f.cmds = append(f.cmds, line)
	if strings.Contains(line, "auth status") && f.failAuth {
		return fmt.Errorf("not logged in")
	}
	if strings.Contains(line, "auth login") && f.failAuth {
		return fmt.Errorf("login failed")
	}
	if strings.Contains(line, "apt-get install") && f.gitAfterApt {
		f.look["git"] = true
	}
	if strings.Contains(line, "repo clone") && len(args) >= 4 {
		f.materialize(args[3])
	}
	return nil
}

func (f *fakeRunner) Output(ctx context.Context, dir string, extra []string, name string, args ...string) (string, error) {
	f.cmds = append(f.cmds, name+" "+strings.Join(args, " "))
	if strings.HasSuffix(name, "node") || strings.HasSuffix(name, "node.exe") {
		f.nodeCalls++
		if f.nodeCalls == 1 {
			return "", fmt.Errorf("missing")
		}
		return "v22.24.0\n", nil
	}
	if strings.HasSuffix(name, "gh") || strings.HasSuffix(name, "gh.exe") {
		f.ghCalls++
		if f.ghCalls == 1 {
			return "", fmt.Errorf("missing")
		}
		return "gh version 2.107.0\n", nil
	}
	if len(args) > 0 && args[0] == "inspect" {
		return "healthy\n", nil
	}
	if name == "ssh" {
		return "Permission denied", fmt.Errorf("ssh failed")
	}
	return "", nil
}

func (f *fakeRunner) Download(ctx context.Context, url, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if strings.Contains(url, "node-v") {
		return writeNodeTar(dest)
	}
	if strings.HasSuffix(dest, ".tar.gz") {
		return writeGhTar(dest)
	}
	return writeGhZip(dest)
}

func verifyPresent(path, _ string) error {
	_, err := os.Stat(path)
	return err
}

func (f *fakeRunner) materialize(dest string) {
	if err := os.MkdirAll(filepath.Join(dest, ".git"), 0o755); err != nil {
		panic(err)
	}
	name := filepath.Base(dest)
	if name == "montaki-skills" || name == "montaki-docs" {
		return
	}
	body := "TWILIO_AUTH_TOKEN=your_auth_token_here\n"
	if name == "montaki-api" {
		body = "DATABASE_URL=postgresql://montaki:montaki@localhost:5432/montaki_dev\n" +
			"FIREBASE_CREDENTIALS={\"type\":\"service_account\",\"project_id\":\"beta-montaki\",...}\n" +
			"DOCUMENT_ENCRYPTION_KEY=replace-with-a-base64-encoded-32-byte-key\n" +
			"DOCUMENT_BLIND_INDEX_KEY=replace-with-a-different-base64-encoded-32-byte-key\n" +
			body
	}
	if err := os.WriteFile(filepath.Join(dest, ".env.example"), []byte(body), 0o644); err != nil {
		panic(err)
	}
}

func envfileLookup(text, key string) (string, bool) {
	// Keep the assertion on the same line format Prepare writes.
	prefix := key + "="
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimPrefix(line, prefix), true
		}
	}
	return "", false
}

func writeNodeTar(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	body := []byte("#!/bin/sh\n")
	for _, name := range []string{"bin/node", "bin/npm", "bin/npx"} {
		hdr := &tar.Header{Name: "node-root/" + name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if _, err := tw.Write(body); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

func writeGhTar(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	body := []byte("gh")
	hdr := &tar.Header{Name: "gh-root/bin/gh", Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	if _, err := tw.Write(body); err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

func writeGhZip(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	w, err := zw.Create("gh-root/bin/gh")
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte("gh")); err != nil {
		return err
	}
	return zw.Close()
}

// envfile import keeps the test tied to the placeholder contract.
var _ = envfile.Result{}
