package fake

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestMenuListsTwilioAndFirebase(t *testing.T) {
	names := namesOf(All())
	if names != "twilio, firebase" {
		t.Fatal(names)
	}
	selected, err := Select([]string{"firebase"})
	if err != nil || len(selected) != 1 || selected[0].Name != "firebase" {
		t.Fatalf("%v %v", selected, err)
	}
	if _, err := Select([]string{"asaas"}); err == nil {
		t.Fatal("asaas is not a fake")
	}
	var menu strings.Builder
	List(&menu)
	if !strings.Contains(menu.String(), "Asaas is not a fake") || !strings.Contains(menu.String(), LocalOTP) {
		t.Fatal(menu.String())
	}
}

func TestTwilioAcceptsTheLocalCode(t *testing.T) {
	server := httptest.NewServer(TwilioHandler(LocalOTP, nil))
	defer server.Close()
	create, err := http.PostForm(server.URL+"/v2/Services/VAtest/Verifications", url.Values{"To": {"+5511999990002"}, "Channel": {"sms"}})
	if err != nil {
		t.Fatal(err)
	}
	body := readAll(t, create)
	if create.StatusCode != http.StatusCreated || !strings.Contains(body, `"status":"pending"`) {
		t.Fatalf("%d %s", create.StatusCode, body)
	}
	denied, err := http.PostForm(server.URL+"/v2/Services/VAtest/VerificationCheck", url.Values{"To": {"+5511999990002"}, "Code": {"111111"}})
	if err != nil {
		t.Fatal(err)
	}
	deniedBody := readAll(t, denied)
	if !strings.Contains(deniedBody, `"status":"pending"`) {
		t.Fatal(deniedBody)
	}
	approved, err := http.PostForm(server.URL+"/v2/Services/VAtest/VerificationCheck", url.Values{"To": {"+5511999990002"}, "Code": {LocalOTP}})
	if err != nil {
		t.Fatal(err)
	}
	approvedBody := readAll(t, approved)
	if approved.StatusCode != http.StatusOK || !strings.Contains(approvedBody, `"status":"approved"`) {
		t.Fatalf("%d %s", approved.StatusCode, approvedBody)
	}
	missing, err := http.PostForm(server.URL+"/v2/Services/VAtest/VerificationCheck", url.Values{"To": {"+5511000000000"}, "Code": {LocalOTP}})
	if err != nil {
		t.Fatal(err)
	}
	missingBody := readAll(t, missing)
	if missing.StatusCode != http.StatusNotFound || !strings.Contains(missingBody, `"code":20404`) {
		t.Fatalf("%d %s", missing.StatusCode, missingBody)
	}
}

func TestFirebaseStoresAndLooksUp(t *testing.T) {
	server := httptest.NewServer(FirebaseHandler(nil))
	defer server.Close()
	prefix := server.URL + "/identitytoolkit.googleapis.com/v1/projects/demo-montaki"
	created, err := http.Post(prefix+"/accounts", "application/json", strings.NewReader(`{"email":"local@example.com"}`))
	if err != nil {
		t.Fatal(err)
	}
	createdBody := readAll(t, created)
	if !strings.Contains(createdBody, `"localId":"local-1"`) {
		t.Fatal(createdBody)
	}
	lookup, err := http.Post(prefix+"/accounts:lookup", "application/json", strings.NewReader(`{"localId":["local-1"]}`))
	if err != nil {
		t.Fatal(err)
	}
	lookupBody := readAll(t, lookup)
	if !strings.Contains(lookupBody, `"email":"local@example.com"`) || !strings.Contains(lookupBody, `"disabled":false`) {
		t.Fatal(lookupBody)
	}
	empty, err := http.Post(prefix+"/accounts:lookup", "application/json", strings.NewReader(`{"localId":["missing"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readAll(t, empty), `"users":[]`) {
		t.Fatal("missing user should be an empty list")
	}
	removed, err := http.Post(prefix+"/accounts:delete", "application/json", strings.NewReader(`{"localId":"local-1"}`))
	if err != nil {
		t.Fatal(err)
	}
	if removed.StatusCode != http.StatusOK {
		t.Fatal(removed.StatusCode)
	}
}

func readAll(t *testing.T, response *http.Response) string {
	t.Helper()
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}
