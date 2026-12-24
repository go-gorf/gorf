package auth

import (
	"bytes"
	"log"
	"strings"
	"testing"
)

func TestSecretOr(t *testing.T) {
	if got := SecretOr("configured"); string(got) != "configured" {
		t.Errorf("a configured secret became %q", got)
	}

	// With none configured it makes one up, says so, and never the same twice.
	var said bytes.Buffer
	log.SetOutput(&said)
	defer log.SetOutput(log.Writer())
	first, second := SecretOr(""), SecretOr("")
	if len(first) < 32 || bytes.Equal(first, second) {
		t.Errorf("made-up secrets of %d bytes, equal: %v", len(first), bytes.Equal(first, second))
	}
	if !strings.Contains(said.String(), "no secret is configured") {
		t.Errorf("nothing was said about the made-up secret: %q", said.String())
	}
	if strings.Contains(said.String(), string(first)) {
		t.Error("the secret itself was logged")
	}
}
