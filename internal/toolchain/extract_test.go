package toolchain

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractKeepsRelativeSymlink(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "node.tar.gz")
	writeTar(t, archive)
	dest := filepath.Join(dir, "out")
	if err := Extract(archive, dest); err != nil {
		t.Fatal(err)
	}
	root, err := SingleRoot(dest)
	if err != nil {
		t.Fatal(err)
	}
	link, err := os.Readlink(filepath.Join(root, "bin", "npm"))
	if err != nil {
		t.Fatal(err)
	}
	if link != "../lib/npm" {
		t.Fatalf("symlink: %s", link)
	}
	bin, err := FindBinary(root, "node")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(bin) != "node" {
		t.Fatal(bin)
	}
}

func TestExtractRejectsEscape(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "bad.tar.gz")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	body := []byte("x")
	hdr := &tar.Header{Name: "../outside.txt", Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	tw.Close()
	gz.Close()
	f.Close()
	if err := Extract(archive, filepath.Join(dir, "out")); err == nil {
		t.Fatal("expected escape to fail")
	}
}

func writeTar(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	defer gz.Close()
	tw := tar.NewWriter(gz)
	defer tw.Close()
	files := []struct {
		name string
		body string
		link bool
	}{
		{name: "node-v22.24.0-test/bin/node", body: "node"},
		{name: "node-v22.24.0-test/lib/npm", body: "npm"},
		{name: "node-v22.24.0-test/bin/npm", link: true},
	}
	for _, file := range files {
		if file.link {
			hdr := &tar.Header{Name: file.name, Mode: 0o777, Typeflag: tar.TypeSymlink, Linkname: "../lib/npm"}
			if err := tw.WriteHeader(hdr); err != nil {
				t.Fatal(err)
			}
			continue
		}
		body := []byte(file.body)
		hdr := &tar.Header{Name: file.name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
}
