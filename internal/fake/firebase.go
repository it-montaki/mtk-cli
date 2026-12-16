package fake

import (
	"encoding/json"
	"net/http"
	"sync"
)

type firebaseUser struct {
	LocalID  string `json:"localId"`
	Email    string `json:"email,omitempty"`
	Phone    string `json:"phoneNumber,omitempty"`
	Disabled bool   `json:"disabled"`
}

type firebaseStore struct {
	mu   sync.Mutex
	byID map[string]firebaseUser
	seq  int
	logf func(string, ...any)
}

// FirebaseHandler serves the Identity Toolkit routes the Admin SDK calls when
// FIREBASE_AUTH_EMULATOR_HOST points at this process.
func FirebaseHandler(logf func(string, ...any)) http.Handler {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	store := &firebaseStore{byID: map[string]firebaseUser{}, logf: logf}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /identitytoolkit.googleapis.com/{version}/projects/{project}/accounts", store.create)
	mux.HandleFunc("POST /identitytoolkit.googleapis.com/{version}/projects/{project}/accounts:lookup", store.lookup)
	mux.HandleFunc("POST /identitytoolkit.googleapis.com/{version}/projects/{project}/accounts:update", store.update)
	mux.HandleFunc("POST /identitytoolkit.googleapis.com/{version}/projects/{project}/accounts:delete", store.remove)
	return mux
}

func (s *firebaseStore) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LocalID string `json:"localId"`
		Email   string `json:"email"`
		Phone   string `json:"phoneNumber"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil && err.Error() != "EOF" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]string{"message": "invalid json"}})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := body.LocalID
	if id == "" {
		s.seq++
		id = "local-" + itoa(s.seq)
	}
	user := firebaseUser{LocalID: id, Email: body.Email, Phone: body.Phone}
	s.byID[id] = user
	s.logf("firebase: user stored %s", id)
	writeJSON(w, http.StatusOK, user)
}

func (s *firebaseStore) lookup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LocalID []string `json:"localId"`
		Email   []string `json:"email"`
		Phone   []string `json:"phoneNumber"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil && err.Error() != "EOF" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]string{"message": "invalid json"}})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var users []firebaseUser
	for _, id := range body.LocalID {
		if user, ok := s.byID[id]; ok {
			users = append(users, user)
		}
	}
	for _, email := range body.Email {
		for _, user := range s.byID {
			if user.Email == email {
				users = append(users, user)
			}
		}
	}
	for _, phone := range body.Phone {
		for _, user := range s.byID {
			if user.Phone == phone {
				users = append(users, user)
			}
		}
	}
	if users == nil {
		users = []firebaseUser{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *firebaseStore) update(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LocalID string `json:"localId"`
		Email   string `json:"email"`
		Disable *bool  `json:"disableUser"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]string{"message": "invalid json"}})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.byID[body.LocalID]
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"users": []firebaseUser{}})
		return
	}
	if body.Email != "" {
		user.Email = body.Email
	}
	if body.Disable != nil {
		user.Disabled = *body.Disable
	}
	s.byID[body.LocalID] = user
	writeJSON(w, http.StatusOK, user)
}

func (s *firebaseStore) remove(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LocalID string `json:"localId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]string{"message": "invalid json"}})
		return
	}
	s.mu.Lock()
	delete(s.byID, body.LocalID)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits [12]byte
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return string(digits[i:])
}
