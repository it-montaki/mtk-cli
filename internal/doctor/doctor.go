// Package doctor reports the tools and repositories setup expects.
package doctor

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/it-montaki/mtk-cli/internal/toolchain"
)

func Run(ctx context.Context, workspace string, stdout io.Writer) int {
	if stdout == nil {
		stdout = os.Stdout
	}
	missing := 0
	missing += check(stdout, "git", "git", "--version")
	if out, err := exec.CommandContext(ctx, "node", "-v").CombinedOutput(); err != nil || !toolchain.NodeAccepts(string(out)) {
		fmt.Fprintf(stdout, "node: missing or older than 22.24 (%s)\n", strings.TrimSpace(string(out)))
		missing++
	} else {
		fmt.Fprintf(stdout, "node: %s\n", strings.TrimSpace(string(out)))
	}
	missing += check(stdout, "gh", "gh", "--version")
	missing += check(stdout, "docker", "docker", "version")
	missing += check(stdout, "docker compose", "docker", "compose", "version")
	if err := exec.CommandContext(ctx, "gh", "auth", "status", "--hostname", "github.com").Run(); err != nil {
		fmt.Fprintln(stdout, "github: not authenticated. mtk setup will ask for login or use SSH.")
		missing++
	} else {
		fmt.Fprintln(stdout, "github: authenticated")
	}
	fmt.Fprintf(stdout, "workspace: %s\n", workspace)
	if missing > 0 {
		fmt.Fprintf(stdout, "doctor: %d check(s) missing. mtk setup installs git, node, and gh.\n", missing)
		return 1
	}
	fmt.Fprintln(stdout, "doctor: ready for mtk setup")
	return 0
}

func check(stdout io.Writer, label, name string, args ...string) int {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		fmt.Fprintf(stdout, "%s: missing\n", label)
		return 1
	}
	line := strings.TrimSpace(string(out))
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	fmt.Fprintf(stdout, "%s: %s\n", label, line)
	return 0
}
