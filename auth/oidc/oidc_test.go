package oidc

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// provider is a small OpenID Connect provider: it describes itself,
// publishes its key and signs tokens.
type provider struct {
	*httptest.Server
	key    *rsa.PrivateKey
	issuer string // what it says its issuer is; its own address unless set
}

func newProvider(t *testing.T) *provider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &provider{key: key}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		issuer := p.issuer
		if issuer == "" {
			issuer = p.URL
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"issuer": issuer, "jwks_uri": p.URL + "/keys"})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		b64 := base64.RawURLEncoding.EncodeToString
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": "k1", "use": "sig", "alg": "RS256",
			"n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Close)
	return p
}

func (p *provider) token(t *testing.T, issuer, audience string) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub": "tom", "iss": issuer, "aud": audience, "exp": time.Now().Add(time.Hour).Unix(),
	})
	token.Header["kid"] = "k1"
	signed, err := token.SignedString(p.key)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

func TestTokensOfTheProviderAreAccepted(t *testing.T) {
	p := newProvider(t)
	tokens, err := New(t.Context(), p.URL+"/", "my-app")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := tokens.Verify(p.token(t, p.URL, "my-app"))
	if err != nil || claims["sub"] != "tom" {
		t.Fatalf("a token of the provider for this app: %v, %v", claims, err)
	}
	if _, err := tokens.Verify(p.token(t, p.URL, "another-app")); err == nil {
		t.Error("a token meant for another app was accepted")
	}
	if _, err := tokens.Verify(p.token(t, "https://evil.example", "my-app")); err == nil {
		t.Error("a token that names another issuer was accepted")
	}
	other := newProvider(t)
	if _, err := tokens.Verify(other.token(t, p.URL, "my-app")); err == nil {
		t.Error("a token signed by another provider was accepted")
	}
}

func TestAProviderThatCannotBeTrustedIsRefused(t *testing.T) {
	p := newProvider(t)
	p.issuer = "https://someone-else.example"
	if _, err := New(t.Context(), p.URL, "my-app"); err == nil {
		t.Error("a description that names another issuer was accepted")
	}

	missing := httptest.NewServer(http.NotFoundHandler())
	defer missing.Close()
	if _, err := New(t.Context(), missing.URL, "my-app"); err == nil {
		t.Error("a provider with no description was accepted")
	}
	for _, bad := range []string{"", "accounts.google.com", "ftp://example.com"} {
		if _, err := New(t.Context(), bad, "my-app"); err == nil {
			t.Errorf("the address %q was accepted", bad)
		}
	}
}
