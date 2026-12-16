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
	if !result.Wrote || result.FirebaseBlocksBoot {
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
	if lookupValue(t, text, "TWILIO_API_BASE_URL") != "http://127.0.0.1:4010" {
		t.Fatalf("twilio base:\n%s", text)
	}
	if lookupValue(t, text, "FIREBASE_AUTH_EMULATOR_HOST") != "127.0.0.1:9099" {
		t.Fatalf("firebase host:\n%s", text)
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

func TestPrepareReplacesWindowsPlaceholders(t *testing.T) {
	dir := t.TempDir()
	example := "DOCUMENT_ENCRYPTION_KEY=replace-with-a-base64-encoded-32-byte-key\r\n" +
		"DOCUMENT_BLIND_INDEX_KEY=replace-with-a-different-base64-encoded-32-byte-key\r\n"
	if err := os.WriteFile(filepath.Join(dir, ".env.example"), []byte(example), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := Prepare(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Wrote {
		t.Fatal("crlf example was not written")
	}
	text, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	body := string(text)
	if strings.Contains(body, "\r") || strings.Contains(body, "replace-with-") {
		t.Fatalf("windows placeholders stayed:\n%s", body)
	}
	assertKey(t, body, "DOCUMENT_ENCRYPTION_KEY")
	assertKey(t, body, "DOCUMENT_BLIND_INDEX_KEY")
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
	text, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(text), "FIREBASE_AUTH_EMULATOR_HOST") {
		t.Fatalf("a real service account was pointed at the fake:\n%s", text)
	}
}

func TestPreparePointsDisabledPaymentsAtTheSandbox(t *testing.T) {
	dir := t.TempDir()
	example := "" +
		"FIREBASE_CREDENTIALS={\"type\":\"service_account\",\"private_key\":\"-----BEGIN PRIVATE KEY-----\\nabc\\n-----END PRIVATE KEY-----\\n\"}\n" +
		"DOCUMENT_ENCRYPTION_KEY=already-a-real-key-that-is-not-the-placeholder\n" +
		"DOCUMENT_BLIND_INDEX_KEY=already-another-real-key-that-is-not-placeholder\n" +
		"TWILIO_AUTH_TOKEN=real-token\n" +
		"PAYMENT_PROVIDER=disabled\n" +
		"PAYMENT_PROVIDER_ENVIRONMENT=sandbox\n" +
		"PAYMENT_PROVIDER_API_KEY=replace-with-sandbox-api-key\n" +
		"PAYMENT_PROVIDER_WEBHOOK_TOKEN=replace-with-independent-webhook-token\n" +
		"PAYMENT_PROVIDER_USER_AGENT=Montaki/1.0 payments@example.com\n" +
		"PAYMENT_RETURN_BASE_URL=https://montaki.com.br\n"
	if err := os.WriteFile(filepath.Join(dir, ".env.example"), []byte(example), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Prepare(dir); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	body := string(text)
	if lookupValue(t, body, "PAYMENT_PROVIDER") != "asaas" || lookupValue(t, body, "PAYMENT_PROVIDER_ENVIRONMENT") != "sandbox" {
		t.Fatal(body)
	}
	if lookupValue(t, body, "PAYMENT_PROVIDER_API_KEY") != "replace-with-sandbox-api-key" {
		t.Fatal("sandbox key was invented")
	}
	if strings.Contains(body, "TWILIO_API_BASE_URL") {
		t.Fatal("a real Twilio token was pointed at the fake")
	}
}

func lookupValue(t *testing.T, text, key string) string {
	t.Helper()
	value, ok := lookup(text, key)
	if !ok {
		t.Fatalf("missing %s in\n%s", key, text)
	}
	return value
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
