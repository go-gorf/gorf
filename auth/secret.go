package auth

import (
	"crypto/rand"
	"log"
)

// SecretOr returns the secret to sign tokens with: the configured one,
// or, when none is configured, one made up for this run. Tokens signed
// with a made-up secret stop working when the program restarts, which is
// fine while developing and wrong in production, so it says so in the log.
func SecretOr(configured string) []byte {
	if configured != "" {
		return []byte(configured)
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		panic(err) // the system has no randomness: nothing can be signed safely
	}
	log.Print("auth: no secret is configured; using one made up for this run, so sign-ins end when the program stops")
	return secret
}
