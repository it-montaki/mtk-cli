// Package fake serves the smallest local APIs the Montaki API needs in
// development. A new fake is one Spec plus a handler.
package fake

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

const (
	// TwilioAddr is the only origin the API accepts for TWILIO_API_BASE_URL.
	TwilioAddr = "127.0.0.1:4010"
	// TwilioBaseURL is written into montaki-api/.env by setup.
	TwilioBaseURL = "http://127.0.0.1:4010"
	// LocalOTP is the code every local verification accepts.
	LocalOTP = "000000"
	// FirebaseAddr matches FIREBASE_AUTH_EMULATOR_HOST.
	FirebaseAddr = "127.0.0.1:9099"
	// FirebaseHost is the host:port value the Admin SDK reads.
	FirebaseHost = "127.0.0.1:9099"
	// FirebaseProject is the demo project the API initializes in development.
	FirebaseProject = "demo-montaki"
)

// Spec is one local fake. Addr is the loopback bind address.
type Spec struct {
	Name    string
	Addr    string
	URL     string
	Summary string
	Handler func() http.Handler
}

// All returns the fakes this CLI can start, in menu order.
func All() []Spec {
	return []Spec{
		{
			Name:    "twilio",
			Addr:    TwilioAddr,
			URL:     TwilioBaseURL,
			Summary: "Twilio Verify. Every check accepts code " + LocalOTP + ".",
			Handler: func() http.Handler { return TwilioHandler(LocalOTP, log.Printf) },
		},
		{
			Name:    "firebase",
			Addr:    FirebaseAddr,
			URL:     "http://" + FirebaseHost,
			Summary: "Firebase Auth admin API. The API project is " + FirebaseProject + ".",
			Handler: func() http.Handler { return FirebaseHandler(log.Printf) },
		},
	}
}

// Select returns every fake when names is empty, or the named fakes in menu order.
func Select(names []string) ([]Spec, error) {
	all := All()
	if len(names) == 0 {
		return all, nil
	}
	wanted := map[string]bool{}
	for _, name := range names {
		wanted[name] = true
	}
	var selected []Spec
	for _, spec := range all {
		if wanted[spec.Name] {
			selected = append(selected, spec)
			delete(wanted, spec.Name)
		}
	}
	if len(wanted) > 0 {
		return nil, fmt.Errorf("unknown fake %s. Known fakes: %s", strings.Join(keys(wanted), ", "), namesOf(all))
	}
	return selected, nil
}

// List prints the menu. Asaas is named here because setup points at its sandbox and this CLI does not fake it.
func List(out io.Writer) {
	fmt.Fprintln(out, "Local fakes")
	for _, spec := range All() {
		fmt.Fprintf(out, "  %-10s %s\n             %s\n", spec.Name, spec.URL, spec.Summary)
	}
	fmt.Fprintln(out, "Asaas is not a fake. mtk setup sets PAYMENT_PROVIDER=asaas and leaves PAYMENT_PROVIDER_ENVIRONMENT=sandbox when the provider is still disabled.")
	fmt.Fprintln(out, "mtk fake up [name...] starts the selected fakes and waits.")
}

// Up binds the selected fakes and blocks until the process is interrupted.
func Up(parent context.Context, names []string, out io.Writer) error {
	selected, err := Select(names)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, len(selected))
	servers := make([]*http.Server, 0, len(selected))
	for _, spec := range selected {
		server := &http.Server{
			Addr:              spec.Addr,
			Handler:           spec.Handler(),
			ReadHeaderTimeout: 5 * time.Second,
		}
		servers = append(servers, server)
		go func() {
			listenErr := server.ListenAndServe()
			if listenErr != nil && listenErr != http.ErrServerClosed {
				errCh <- fmt.Errorf("%s: %w", spec.Name, listenErr)
			}
		}()
		fmt.Fprintf(out, "%s listening on %s\n", spec.Name, spec.URL)
	}
	var serveErr error
	select {
	case <-ctx.Done():
	case serveErr = <-errCh:
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for _, server := range servers {
		_ = server.Shutdown(shutdownCtx)
	}
	return serveErr
}

func namesOf(specs []Spec) string {
	names := make([]string, len(specs))
	for i, spec := range specs {
		names[i] = spec.Name
	}
	return strings.Join(names, ", ")
}

func keys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	return out
}
