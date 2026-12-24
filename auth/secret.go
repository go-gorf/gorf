package auth

import (
	"crypto/rand"
	"log"
	"os"
)

// EnvSecret is the environment variable that holds the secret a project
// signs its tokens with. It is gorf's own, the same in every project.
const EnvSecret = "GORF_SECRET"

// Secret returns the secret to sign tokens with: the one in GORF_SECRET,
// or, when there is none, one made up for this run. Tokens signed with a
// made-up secret stop working when the program restarts, which is fine
// while developing and wrong in production, so it says so in the log.
func Secret() []byte {
	if configured := os.Getenv(EnvSecret); configured != "" {
		return []byte(configured)
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		panic(err) // the system has no randomness: nothing can be signed safely
	}
	log.Print("auth: " + EnvSecret + " is not set; using a secret made up for this run, so sign-ins end when the program stops")
	return secret
}
