package conformance_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/concertalis/jsonetto/conformance"
)

// TestAll runs every conformance check against this module.
func TestAll(t *testing.T) {
	conformance.All(t)
}

// TestRoundTrip checks the adapter-facing helper on a type the package does not
// own.
func TestRoundTrip(t *testing.T) {
	type user struct {
		Name string `json:"name"`
		Age  int    `json:"age"`
	}

	conformance.RoundTrip[user](t, "user", []byte(`{"age":30,"name":"Ada"}`),
		func(u *user) { u.Name = "Grace" },
		`{"age":30,"name":"Grace"}`,
	)
}

// TestRoundTripReportsAFailure guards the helper itself: a mismatched want must
// reach the reporter instead of passing silently.
func TestRoundTripReportsAFailure(t *testing.T) {
	type user struct {
		Name string `json:"name"`
	}

	reporter := &recordingReporter{}
	conformance.RoundTrip[user](reporter, "user", []byte(`{"name":"Ada"}`), nil, `{"name":"Wrong"}`)
	if len(reporter.failures) != 1 || !strings.Contains(reporter.failures[0], `{"name":"Ada"}`) {
		t.Fatalf("RoundTrip reported %v, want one failure naming the actual output", reporter.failures)
	}

	passing := &recordingReporter{}
	conformance.RoundTrip[user](passing, "user", []byte(`{"name":"Ada"}`), nil, `{"name":"Ada"}`)
	if len(passing.failures) != 0 {
		t.Fatalf("RoundTrip reported a passing case as failed: %v", passing.failures)
	}
}

// recordingReporter collects failures without failing the enclosing test.
type recordingReporter struct {
	failures []string
}

func (r *recordingReporter) Helper() {}

func (r *recordingReporter) Errorf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}
