package toolchain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	NodeVersion = "22.24.0"
	GhVersion   = "2.107.0"
)

type Asset struct {
	Name   string
	URL    string
	SHA256 string
}

func Node(goos, goarch string) (Asset, error) {
	name, err := nodeName(goos, goarch)
	if err != nil {
		return Asset{}, err
	}
	sum, ok := nodeSums[name]
	if !ok {
		return Asset{}, fmt.Errorf("no checksum for %s", name)
	}
	return Asset{
		Name:   name,
		URL:    "https://nodejs.org/dist/v" + NodeVersion + "/" + name,
		SHA256: sum,
	}, nil
}

func Gh(goos, goarch string) (Asset, error) {
	name, err := ghName(goos, goarch)
	if err != nil {
		return Asset{}, err
	}
	sum, ok := ghSums[name]
	if !ok {
		return Asset{}, fmt.Errorf("no checksum for %s", name)
	}
	return Asset{
		Name:   name,
		URL:    "https://github.com/cli/cli/releases/download/v" + GhVersion + "/" + name,
		SHA256: sum,
	}, nil
}

func nodeName(goos, goarch string) (string, error) {
	arch := nodeArch(goarch)
	if arch == "" {
		return "", fmt.Errorf("unsupported architecture %s", goarch)
	}
	switch goos {
	case "darwin":
		return "node-v" + NodeVersion + "-darwin-" + arch + ".tar.gz", nil
	case "linux":
		return "node-v" + NodeVersion + "-linux-" + arch + ".tar.gz", nil
	case "windows":
		if arch != "x64" {
			return "", fmt.Errorf("unsupported windows architecture %s", goarch)
		}
		return "node-v" + NodeVersion + "-win-x64.zip", nil
	default:
		return "", fmt.Errorf("unsupported operating system %s", goos)
	}
}

func ghName(goos, goarch string) (string, error) {
	switch goos {
	case "darwin":
		return ghZip("macOS", ghArch(goarch))
	case "linux":
		arch := ghArch(goarch)
		if arch == "" {
			return "", fmt.Errorf("unsupported architecture %s", goarch)
		}
		return "gh_" + GhVersion + "_linux_" + arch + ".tar.gz", nil
	case "windows":
		if goarch != "amd64" {
			return "", fmt.Errorf("unsupported windows architecture %s", goarch)
		}
		return "gh_" + GhVersion + "_windows_amd64.zip", nil
	default:
		return "", fmt.Errorf("unsupported operating system %s", goos)
	}
}

func ghZip(osName, arch string) (string, error) {
	if arch == "" {
		return "", fmt.Errorf("unsupported architecture")
	}
	return "gh_" + GhVersion + "_" + osName + "_" + arch + ".zip", nil
}

func nodeArch(goarch string) string {
	switch goarch {
	case "arm64":
		return "arm64"
	case "amd64":
		return "x64"
	default:
		return ""
	}
}

func ghArch(goarch string) string {
	switch goarch {
	case "arm64":
		return "arm64"
	case "amd64":
		return "amd64"
	default:
		return ""
	}
}

// NodeAccepts reports whether `node -v` output is at least 22.24.
func NodeAccepts(raw string) bool {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "v")
	var major, minor int
	if _, err := fmt.Sscanf(raw, "%d.%d", &major, &minor); err != nil {
		return false
	}
	if major > 22 {
		return true
	}
	return major == 22 && minor >= 24
}

func VerifySHA256(path, want string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, want) {
		return fmt.Errorf("checksum mismatch for %s", path)
	}
	return nil
}

// Checksums from nodejs.org SHASUMS256.txt for v22.24.0 and the GitHub CLI v2.107.0 release assets.
var nodeSums = map[string]string{
	"node-v" + NodeVersion + "-darwin-arm64.tar.gz": "3c50870c74752340f1413be9b5005f1b1d71dbbe8e1a890a9425568614a75b5b",
	"node-v" + NodeVersion + "-darwin-x64.tar.gz":   "c31d8e8e0312aa534472f9bbc08745cc00df11ec32038a29a52c34a486478741",
	"node-v" + NodeVersion + "-linux-arm64.tar.gz":  "c43161714546e5d65752727747aa2cec49248b03429bc26d406a8c1b097cee85",
	"node-v" + NodeVersion + "-linux-x64.tar.gz":    "041b90ba23e6cdf953295aa9eb437e4eba1e161eb492d52b63c1860ae428a463",
	"node-v" + NodeVersion + "-win-x64.zip":         "4263b6f719b291ceec663d4416100e745429f3981e76eb97d362409e635e3366",
}

var ghSums = map[string]string{
	"gh_" + GhVersion + "_macOS_arm64.zip":    "91e143fc21df77ec3130b7e68711f71075dd6aae330296f25fc8819a2f574fbe",
	"gh_" + GhVersion + "_macOS_amd64.zip":    "fdaeb8bc75e2af94ef5beb57723c9d7521e546070479dffa370f98de95f006be",
	"gh_" + GhVersion + "_linux_arm64.tar.gz": "2aa49071b5cc4665ae6f3af7d513f874fa9a648daf0aa4107f0630444ffbca1f",
	"gh_" + GhVersion + "_linux_amd64.tar.gz": "3ff57ee1d323cf8ccb836f8fa4e59b9490aec0ebf596478e90f2ddd796bbb270",
	"gh_" + GhVersion + "_windows_amd64.zip":  "c3614688f33174151507c695fecdcf6cb66455106a6c6bcd765d6b1ef71c2135",
}
