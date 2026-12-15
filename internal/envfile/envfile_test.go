package envfile

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareGeneratesDocumentKeysAndKeepsFirebasePlaceholder(t *testing.T) {
	dir := t.TempDir()
	example := "" +
		"DATABASE_URL=postgresql://montaki:montaki@localhost:5432/montaki_dev\n" +
		"FIREBASE_CREDENTIALS={\"type\":\"service_account\",\"project_id\":\"beta-montaki\",...}\n" +
		"DOCUMENT_ENCRYPTION_KEY=replace-with-a-base64-encoded-32-byte-key\n" +
		"DOCUMENT_BLIND_INDEX_KEY=replace-with-a-different-base64-encoded-32-byte-key\n" +
		"TWILIO_AUTH_TOKEN=your_auth_token_here\n"
	if err := os.WriteFile(filepath.Join(dir, ".env.example"), []byte(example), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := Prepare(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Wrote || !result.FirebaseBlocksBoot {
		t.Fatalf("result: %+v", result)
	}
	envText, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(envText)
	if strings.Contains(text, "replace-with-") {
		t.Fatalf("placeholder left in place:\n%s", text)
	}
	if !strings.Contains(text, "beta-montaki") || !strings.Contains(text, "your_auth_token_here") {
		t.Fatalf("third-party placeholders were rewritten:\n%s", text)
	}
	assertKey(t, text, "DOCUMENT_ENCRYPTION_KEY")
	assertKey(t, text, "DOCUMENT_BLIND_INDEX_KEY")
	info, err := os.Stat(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode: %o", info.Mode().Perm())
	}

	again, err := Prepare(dir)
	if err != nil {
		t.Fatal(err)
	}
	if again.Wrote {
		t.Fatal("second prepare rewrote an env that already had keys")
	}
	next, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if string(next) != text {
		t.Fatal("document keys changed on the second run")
	}
}

func TestPrepareAcceptsServiceAccount(t *testing.T) {
	dir := t.TempDir()
	example := "FIREBASE_CREDENTIALS={\"type\":\"service_account\",\"private_key\":\"-----BEGIN PRIVATE KEY-----\\nabc\\n-----END PRIVATE KEY-----\\n\"}\n" +
		"DOCUMENT_ENCRYPTION_KEY=replace-with-a-base64-encoded-32-byte-key\n" +
		"DOCUMENT_BLIND_INDEX_KEY=replace-with-a-different-base64-encoded-32-byte-key\n"
	if err := os.WriteFile(filepath.Join(dir, ".env.example"), []byte(example), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := Prepare(dir)
	if err != nil {
		t.Fatal(err)
	}
	if result.FirebaseBlocksBoot {
		t.Fatal("a service account should not block boot")
	}
}

func assertKey(t *testing.T, text, key string) {
	t.Helper()
	value, ok := lookup(text, key)
	if !ok {
		t.Fatalf("missing %s", key)
	}
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 32 {
		t.Fatalf("%s decoded to %d bytes", key, len(raw))
	}
}
