package fake

import (
	"encoding/json"
	"net/http"
	"sync"
)

type twilioStore struct {
	mu     sync.Mutex
	code   string
	phones map[string]struct{}
	logf   func(string, ...any)
}

// TwilioHandler serves the two Verify calls the API adapter makes.
// POST /v2/Services/{sid}/Verifications stores the phone.
// POST /v2/Services/{sid}/VerificationCheck returns status approved for the local code.
func TwilioHandler(code string, logf func(string, ...any)) http.Handler {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	store := &twilioStore{code: code, phones: map[string]struct{}{}, logf: logf}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/Services/{sid}/Verifications", store.create)
	mux.HandleFunc("POST /v2/Services/{sid}/VerificationCheck", store.check)
	return mux
}

func (s *twilioStore) create(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeTwilio(w, http.StatusBadRequest, map[string]any{"code": 60200, "message": "invalid form"})
		return
	}
	phone := formValue(r, "To", "to")
	if phone == "" {
		writeTwilio(w, http.StatusBadRequest, map[string]any{"code": 60200, "message": "To is required"})
		return
	}
	s.mu.Lock()
	s.phones[phone] = struct{}{}
	s.mu.Unlock()
	s.logf("twilio: verification stored, code %s", s.code)
	writeTwilio(w, http.StatusCreated, map[string]any{
		"sid":         "VElocal",
		"service_sid": r.PathValue("sid"),
		"account_sid": "AClocal",
		"to":          phone,
		"channel":     formValue(r, "Channel", "channel"),
		"status":      "pending",
		"valid":       false,
	})
}

func (s *twilioStore) check(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeTwilio(w, http.StatusBadRequest, map[string]any{"code": 60200, "message": "invalid form"})
		return
	}
	phone := formValue(r, "To", "to")
	s.mu.Lock()
	_, ok := s.phones[phone]
	s.mu.Unlock()
	if phone == "" || !ok {
		writeTwilio(w, http.StatusNotFound, map[string]any{"code": 20404, "message": "verification not found", "status": 404})
		return
	}
	approved := r.Form.Get("Code") == s.code || r.Form.Get("code") == s.code
	status := "pending"
	if approved {
		status = "approved"
	}
	writeTwilio(w, http.StatusOK, map[string]any{
		"sid":         "VElocal",
		"service_sid": r.PathValue("sid"),
		"account_sid": "AClocal",
		"to":          phone,
		"status":      status,
		"valid":       approved,
	})
}

func formValue(r *http.Request, names ...string) string {
	for _, name := range names {
		if value := r.Form.Get(name); value != "" {
			return value
		}
	}
	return ""
}

func writeTwilio(w http.ResponseWriter, status int, body map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
