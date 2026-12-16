package toolchain

import "testing"

func TestNodeAndGhAssets(t *testing.T) {
	cases := []struct {
		goos, goarch, node, gh string
	}{
		{"darwin", "arm64", "node-v22.24.0-darwin-arm64.tar.gz", "gh_2.107.0_macOS_arm64.zip"},
		{"darwin", "amd64", "node-v22.24.0-darwin-x64.tar.gz", "gh_2.107.0_macOS_amd64.zip"},
		{"linux", "arm64", "node-v22.24.0-linux-arm64.tar.gz", "gh_2.107.0_linux_arm64.tar.gz"},
		{"linux", "amd64", "node-v22.24.0-linux-x64.tar.gz", "gh_2.107.0_linux_amd64.tar.gz"},
		{"windows", "amd64", "node-v22.24.0-win-x64.zip", "gh_2.107.0_windows_amd64.zip"},
	}
	for _, tc := range cases {
		node, err := Node(tc.goos, tc.goarch)
		if err != nil {
			t.Fatal(err)
		}
		if node.Name != tc.node || len(node.SHA256) != 64 {
			t.Fatalf("node %s/%s: %+v", tc.goos, tc.goarch, node)
		}
		gh, err := Gh(tc.goos, tc.goarch)
		if err != nil {
			t.Fatal(err)
		}
		if gh.Name != tc.gh || len(gh.SHA256) != 64 {
			t.Fatalf("gh %s/%s: %+v", tc.goos, tc.goarch, gh)
		}
	}
	if _, err := Node("linux", "386"); err == nil {
		t.Fatal("expected unsupported arch")
	}
}

func TestNodeAccepts(t *testing.T) {
	if !NodeAccepts("v22.24.0") || !NodeAccepts("v22.25.0") || !NodeAccepts("v24.0.0") {
		t.Fatal("accepted versions rejected")
	}
	if NodeAccepts("v22.12.0") || NodeAccepts("v22.23.9") || NodeAccepts("v22.11.9") || NodeAccepts("v20.19.0") || NodeAccepts("nope") {
		t.Fatal("old or invalid version accepted")
	}
}
