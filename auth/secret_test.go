package auth

import (
	"bytes"
	"log"
	"strings"
	"testing"
)

func TestSecret(t *testing.T) {
	t.Setenv(EnvSecret, "configured")
	if got := Secret(); string(got) != "configured" {
		t.Errorf("a configured secret became %q", got)
	}
	t.Setenv(EnvSecret, "")

	// With none configured it makes one up, says so, and never the same twice.
	var said bytes.Buffer
	log.SetOutput(&said)
	defer log.SetOutput(log.Writer())
	first, second := Secret(), Secret()
	if len(first) < 32 || bytes.Equal(first, second) {
		t.Errorf("made-up secrets of %d bytes, equal: %v", len(first), bytes.Equal(first, second))
	}
	if !strings.Contains(said.String(), "GORF_SECRET is not set") {
		t.Errorf("nothing was said about the made-up secret: %q", said.String())
	}
	if strings.Contains(said.String(), string(first)) {
		t.Error("the secret itself was logged")
	}
}
