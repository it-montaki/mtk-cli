// Package envfile copies .env.example and fills only the local keys the
// example tells the operator to generate. Third-party credentials are left
// untouched.
package envfile

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/it-montaki/mtk-cli/internal/fake"
)

const (
	encryptionKey         = "DOCUMENT_ENCRYPTION_KEY"
	blindIndexKey         = "DOCUMENT_BLIND_INDEX_KEY"
	encryptionPlaceholder = "replace-with-a-base64-encoded-32-byte-key"
	blindPlaceholder      = "replace-with-a-different-base64-encoded-32-byte-key"
	firebaseKey           = "FIREBASE_CREDENTIALS"
	twilioTokenKey        = "TWILIO_AUTH_TOKEN"
	twilioBaseKey         = "TWILIO_API_BASE_URL"
	firebaseHostKey       = "FIREBASE_AUTH_EMULATOR_HOST"
	twilioExampleToken    = "your_auth_token_here"
	paymentProviderKey    = "PAYMENT_PROVIDER"
	paymentEnvKey         = "PAYMENT_PROVIDER_ENVIRONMENT"
	paymentAPIKey         = "PAYMENT_PROVIDER_API_KEY"
	paymentWebhookKey     = "PAYMENT_PROVIDER_WEBHOOK_TOKEN"
	paymentUserAgentKey   = "PAYMENT_PROVIDER_USER_AGENT"
	paymentReturnKey      = "PAYMENT_RETURN_BASE_URL"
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
	updated, generated := fillDocumentKeys(normalizeNewlines(string(current)))
	updated, pointed := pointLocalServices(updated)
	result := Result{FirebaseBlocksBoot: firebaseBlocks(updated)}
	if generated {
		result.Notes = append(result.Notes, "generated local document keys")
	}
	result.Notes = append(result.Notes, pointed...)
	if !existed || updated != string(current) {
		if err := os.WriteFile(destPath, []byte(updated), 0o600); err != nil {
			return Result{}, err
		}
		result.Wrote = true
	}
	return result, nil
}

func normalizeNewlines(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.ReplaceAll(text, "\r", "\n")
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

func pointLocalServices(text string) (string, []string) {
	var notes []string
	token, hasToken := lookup(text, twilioTokenKey)
	if hasToken && token == twilioExampleToken {
		if current, ok := lookup(text, twilioBaseKey); !ok || current == "" {
			text = set(text, twilioBaseKey, fake.TwilioBaseURL)
			notes = append(notes, "pointed Twilio Verify at the local fake")
		}
	}
	if credentialsNeedFake(text) {
		text = set(text, firebaseHostKey, fake.FirebaseHost)
		notes = append(notes, "pointed Firebase Auth admin at the local fake")
	}
	if next, ok := pointAsaasSandbox(text); ok {
		text = next
		notes = append(notes, "pointed payments at the Asaas sandbox")
	}
	return text, notes
}

func pointAsaasSandbox(text string) (string, bool) {
	provider, ok := lookup(text, paymentProviderKey)
	if !ok || provider != "disabled" {
		return text, false
	}
	environment, hasEnv := lookup(text, paymentEnvKey)
	if hasEnv && environment != "" && environment != "sandbox" {
		return text, false
	}
	apiKey, _ := lookup(text, paymentAPIKey)
	webhook, _ := lookup(text, paymentWebhookKey)
	agent, _ := lookup(text, paymentUserAgentKey)
	returnURL, _ := lookup(text, paymentReturnKey)
	if strings.TrimSpace(apiKey) == "" || strings.TrimSpace(agent) == "" || !httpsOrigin(returnURL) {
		return text, false
	}
	if len(webhook) < 32 || len(webhook) > 255 || webhook == apiKey {
		return text, false
	}
	text = set(text, paymentProviderKey, "asaas")
	if !hasEnv || environment == "" {
		text = set(text, paymentEnvKey, "sandbox")
	}
	return text, true
}

func httpsOrigin(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}
	return parsed.Scheme == "https" && parsed.Host != "" && parsed.Path == "" && parsed.RawQuery == "" && parsed.User == nil
}

func localFirebase(text string) bool {
	host, ok := lookup(text, firebaseHostKey)
	return ok && (host == fake.FirebaseHost || host == "localhost:9099")
}

func credentialsNeedFake(text string) bool {
	value, ok := lookup(text, firebaseKey)
	if !ok || strings.TrimSpace(value) == "" || localFirebase(text) {
		return false
	}
	return !serviceAccountJSON(value)
}

func firebaseBlocks(text string) bool {
	if localFirebase(text) {
		return false
	}
	value, ok := lookup(text, firebaseKey)
	if !ok || strings.TrimSpace(value) == "" {
		return true
	}
	return !serviceAccountJSON(value)
}

func serviceAccountJSON(value string) bool {
	var parsed map[string]any
	if err := json.Unmarshal([]byte(value), &parsed); err != nil {
		return false
	}
	if parsed["type"] != "service_account" {
		return false
	}
	key, _ := parsed["private_key"].(string)
	return strings.Contains(key, "BEGIN PRIVATE KEY")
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
