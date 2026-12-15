// Package run is the process boundary mtk uses to install tools and run repo scripts.
package run

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
)

type Runner interface {
	LookPath(file string) (string, error)
	Run(ctx context.Context, dir string, extra []string, name string, args ...string) error
	Output(ctx context.Context, dir string, extra []string, name string, args ...string) (string, error)
	Download(ctx context.Context, url, dest string) error
}

type Host struct{}

func (Host) LookPath(file string) (string, error) {
	return exec.LookPath(file)
}

func (Host) Run(ctx context.Context, dir string, extra []string, name string, args ...string) error {
	cmd := command(ctx, dir, extra, name, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func (Host) Output(ctx context.Context, dir string, extra []string, name string, args ...string) (string, error) {
	cmd := command(ctx, dir, extra, name, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (Host) Download(ctx context.Context, url, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "mtk-cli")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	if err := os.MkdirAll(dirOf(dest), 0o755); err != nil {
		return err
	}
	partial := dest + ".partial"
	f, err := os.OpenFile(partial, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(f, resp.Body)
	closeErr := f.Close()
	if copyErr != nil {
		os.Remove(partial)
		return copyErr
	}
	if closeErr != nil {
		os.Remove(partial)
		return closeErr
	}
	return os.Rename(partial, dest)
}

func command(ctx context.Context, dir string, extra []string, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = mergeEnv(os.Environ(), extra)
	return cmd
}

func mergeEnv(base, extra []string) []string {
	if len(extra) == 0 {
		return base
	}
	index := map[string]int{}
	out := append([]string{}, base...)
	for i, item := range out {
		if key, _, ok := strings.Cut(item, "="); ok {
			index[key] = i
		}
	}
	for _, item := range extra {
		key, _, ok := strings.Cut(item, "=")
		if !ok {
			continue
		}
		if at, exists := index[key]; exists {
			out[at] = item
			continue
		}
		index[key] = len(out)
		out = append(out, item)
	}
	return out
}

func dirOf(path string) string {
	i := strings.LastIndex(path, string(os.PathSeparator))
	if i < 0 {
		return "."
	}
	return path[:i]
}
