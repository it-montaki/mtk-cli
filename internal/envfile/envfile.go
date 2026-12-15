// Package envfile copies .env.example and fills only the local keys the
// example tells the operator to generate. Third-party credentials are left
// untouched.
package envfile

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	encryptionKey         = "DOCUMENT_ENCRYPTION_KEY"
	blindIndexKey         = "DOCUMENT_BLIND_INDEX_KEY"
	encryptionPlaceholder = "replace-with-a-base64-encoded-32-byte-key"
	blindPlaceholder      = "replace-with-a-different-base64-encoded-32-byte-key"
	firebaseKey           = "FIREBASE_CREDENTIALS"
)

type Result struct {
	Wrote bool
	Notes []string
	// FirebaseBlocksBoot is true when the API process cannot start because
	// FIREBASE_CREDENTIALS is missing or is not a service-account JSON.
	FirebaseBlocksBoot bool
}

// Prepare reads .env when it already exists and .env.example otherwise.
// It replaces the two documented placeholder document keys with random
// 32-byte values. An existing real value is kept.
func Prepare(dir string) (Result, error) {
	examplePath := filepath.Join(dir, ".env.example")
	destPath := filepath.Join(dir, ".env")
	example, err := os.ReadFile(examplePath)
	if err != nil {
		return Result{}, fmt.Errorf("read %s: %w", examplePath, err)
	}
	current := example
	_, statErr := os.Stat(destPath)
	existed := statErr == nil
	if existed {
		current, err = os.ReadFile(destPath)
		if err != nil {
			return Result{}, err
		}
	} else if !os.IsNotExist(statErr) {
		return Result{}, statErr
	}
	updated, generated := fillDocumentKeys(string(current))
	result := Result{FirebaseBlocksBoot: firebaseBlocks(updated)}
	if generated {
		result.Notes = append(result.Notes, "generated local document keys")
	}
	if !existed || updated != string(current) {
		if err := os.WriteFile(destPath, []byte(updated), 0o600); err != nil {
			return Result{}, err
		}
		result.Wrote = true
	}
	return result, nil
}

func fillDocumentKeys(text string) (string, bool) {
	changed := false
	for _, item := range []struct{ key, placeholder string }{
		{encryptionKey, encryptionPlaceholder},
		{blindIndexKey, blindPlaceholder},
	} {
		value, ok := lookup(text, item.key)
		if ok && value != item.placeholder && value != "" {
			continue
		}
		text = set(text, item.key, randomKey())
		changed = true
	}
	return text, changed
}

func randomKey() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return base64.StdEncoding.EncodeToString(buf)
}

func firebaseBlocks(text string) bool {
	value, ok := lookup(text, firebaseKey)
	if !ok || strings.TrimSpace(value) == "" {
		return true
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(value), &parsed); err != nil {
		return true
	}
	if parsed["type"] != "service_account" {
		return true
	}
	key, _ := parsed["private_key"].(string)
	return !strings.Contains(key, "BEGIN PRIVATE KEY")
}

func lookup(text, key string) (string, bool) {
	prefix := key + "="
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimPrefix(line, prefix), true
		}
	}
	return "", false
}

func set(text, key, value string) string {
	prefix := key + "="
	lines := strings.Split(text, "\n")
	found := false
	for i, line := range lines {
		if strings.HasPrefix(line, prefix) {
			lines[i] = prefix + value
			found = true
		}
	}
	if !found {
		lines = append(lines, prefix+value)
	}
	return strings.Join(lines, "\n")
}
