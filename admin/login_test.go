package admin

import (
	"testing"
	"time"
)

func TestFailuresAreForgottenAfterAMinute(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	a := newAttempts()
	a.now = func() time.Time { return now }

	for range attemptsAllowed {
		a.failed("1.2.3.4")
	}
	if a.allowed("1.2.3.4") {
		t.Fatal("a client that failed five times may try again at once")
	}
	if !a.allowed("5.6.7.8") {
		t.Fatal("another client is made to wait too")
	}
	now = now.Add(attemptsWindow + time.Second)
	if !a.allowed("1.2.3.4") {
		t.Fatal("the client still has to wait after a minute")
	}
	if len(a.failures) != 0 {
		t.Fatalf("old failures are kept: %v", a.failures)
	}
}
