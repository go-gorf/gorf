package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-gorf/gorf"
	"github.com/golang-jwt/jwt/v5"
)

var secret = []byte("a-secret-that-is-long-enough-to-use!")

func init() { gin.SetMode(gin.TestMode) }

// project serves /me, which says who is signed in.
func project(t *testing.T, j *JWT) *gorf.Project {
	t.Helper()
	app := &gorf.BaseApp{Title: "me", RoutesFunc: func(r *gorf.Router) {
		r.GET("/me", gorf.Require(gorf.ActionRetrieve, gorf.IsAuthenticated), func(c *gin.Context) {
			user, _ := gorf.CurrentUser(c)
			c.JSON(http.StatusOK, gin.H{"id": user.ID()})
		})
	}}
	p, err := gorf.New(gorf.Settings{Authenticators: []gorf.Authenticator{j}}, app)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// me asks /me with an Authorization header and returns the status and id.
func me(p *gorf.Project, authorization string) (int, string) {
	req := httptest.NewRequest("GET", "/me", nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	w := httptest.NewRecorder()
	p.ServeHTTP(w, req)
	var reply struct{ ID string }
	_ = json.Unmarshal(w.Body.Bytes(), &reply)
	return w.Code, reply.ID
}

func hmacToken(t *testing.T, key []byte, claims jwt.MapClaims) string {
	t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func in(d time.Duration) int64 { return time.Now().Add(d).Unix() }

func TestHMAC(t *testing.T) {
	j, err := NewHMAC(secret)
	if err != nil {
		t.Fatal(err)
	}
	j.Issuer, j.Audience = "issuer", "api"
	p := project(t, j)
	good := jwt.MapClaims{"sub": "tom", "exp": in(time.Hour), "iss": "issuer", "aud": "api"}
	with := func(change func(jwt.MapClaims)) jwt.MapClaims {
		claims := jwt.MapClaims{}
		for k, v := range good {
			claims[k] = v
		}
		change(claims)
		return claims
	}
	unsigned, _ := jwt.NewWithClaims(jwt.SigningMethodNone, good).SignedString(jwt.UnsafeAllowNoneSignatureType)

	cases := []struct {
		name, header string
		status       int
	}{
		{"a good token", "Bearer " + hmacToken(t, secret, good), http.StatusOK},
		{"the scheme in lower case", "bearer " + hmacToken(t, secret, good), http.StatusOK},
		{"no header", "", http.StatusUnauthorized},
		{"another scheme", "Basic dG9tOnRvbQ==", http.StatusUnauthorized},
		{"not a token", "Bearer nonsense", http.StatusUnauthorized},
		{"an empty token", "Bearer ", http.StatusUnauthorized},
		{"another secret", "Bearer " + hmacToken(t, []byte("another-secret-that-is-long-enough!!"), good), http.StatusUnauthorized},
		{"expired", "Bearer " + hmacToken(t, secret, with(func(c jwt.MapClaims) { c["exp"] = in(-time.Minute) })), http.StatusUnauthorized},
		{"no expiry", "Bearer " + hmacToken(t, secret, with(func(c jwt.MapClaims) { delete(c, "exp") })), http.StatusUnauthorized},
		{"another issuer", "Bearer " + hmacToken(t, secret, with(func(c jwt.MapClaims) { c["iss"] = "someone" })), http.StatusUnauthorized},
		{"another audience", "Bearer " + hmacToken(t, secret, with(func(c jwt.MapClaims) { c["aud"] = "other" })), http.StatusUnauthorized},
		{"no subject", "Bearer " + hmacToken(t, secret, with(func(c jwt.MapClaims) { delete(c, "sub") })), http.StatusUnauthorized},
		{"unsigned", "Bearer " + unsigned, http.StatusUnauthorized},
	}
	for _, tc := range cases {
		status, id := me(p, tc.header)
		if status != tc.status {
			t.Errorf("%s: got %d, want %d", tc.name, status, tc.status)
		}
		if status == http.StatusOK && id != "tom" {
			t.Errorf("%s: signed in as %q", tc.name, id)
		}
	}
}

func TestShortSecretIsRefused(t *testing.T) {
	if _, err := NewHMAC([]byte("short")); err == nil {
		t.Fatal("a five byte secret was accepted")
	}
}

// Many requests at once must each be answered as their own user: the
// middleware this replaces kept the token on a value they all shared.
func TestRequestsAtOnceKeepTheirOwnUser(t *testing.T) {
	j, _ := NewHMAC(secret)
	p := project(t, j)
	var wg sync.WaitGroup
	for i := range 64 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			want := fmt.Sprintf("user-%d", i)
			token := hmacToken(t, secret, jwt.MapClaims{"sub": want, "exp": in(time.Hour)})
			for range 20 {
				if status, id := me(p, "Bearer "+token); status != http.StatusOK || id != want {
					t.Errorf("%s was answered %d as %q", want, status, id)
					return
				}
			}
		}()
	}
	wg.Wait()
}

type account string

func (a account) ID() string { return string(a) }

func TestLoadUser(t *testing.T) {
	j, _ := NewHMAC(secret)
	j.LoadUser = func(_ context.Context, claims jwt.MapClaims) (gorf.User, error) {
		if claims["sub"] == "gone" {
			return nil, gorf.ErrNotFound
		}
		return account("account-of-" + claims["sub"].(string)), nil
	}
	p := project(t, j)
	if status, id := me(p, "Bearer "+hmacToken(t, secret, jwt.MapClaims{"sub": "tom", "exp": in(time.Hour)})); status != http.StatusOK || id != "account-of-tom" {
		t.Fatalf("got %d %q", status, id)
	}
	if status, _ := me(p, "Bearer "+hmacToken(t, secret, jwt.MapClaims{"sub": "gone", "exp": in(time.Hour)})); status != http.StatusUnauthorized {
		t.Fatalf("a token for a user that is gone: got %d", status)
	}
}

func TestJWKS(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.RawURLEncoding.EncodeToString
	keys := gin.H{"keys": []gin.H{{
		"kty": "RSA", "kid": "key-1", "use": "sig", "alg": "RS256",
		"n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes()),
	}}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(keys)
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	j, err := NewJWKS(ctx, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	p := project(t, j)

	sign := func(k *rsa.PrivateKey, kid string) string {
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"sub": "tom", "exp": in(time.Hour)})
		token.Header["kid"] = kid
		signed, err := token.SignedString(k)
		if err != nil {
			t.Fatal(err)
		}
		return signed
	}
	if status, id := me(p, "Bearer "+sign(key, "key-1")); status != http.StatusOK || id != "tom" {
		t.Fatalf("a token signed with the published key: got %d %q", status, id)
	}
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	if status, _ := me(p, "Bearer "+sign(other, "key-1")); status != http.StatusUnauthorized {
		t.Fatalf("a token signed with another key: got %d", status)
	}
	// The public key is no secret: a token signed with it as an HMAC
	// secret must not pass.
	if status, _ := me(p, "Bearer "+hmacToken(t, key.N.Bytes(), jwt.MapClaims{"sub": "tom", "exp": in(time.Hour)})); status != http.StatusUnauthorized {
		t.Fatalf("an HMAC token against published keys: got %d", status)
	}

	if _, err := NewJWKS(ctx, "not-an-address"); err == nil {
		t.Fatal("a JWKS address that is none was accepted")
	}
}

func TestSign(t *testing.T) {
	j, _ := NewHMAC(secret)
	j.Issuer, j.Audience = "issuer", "api"
	token, err := j.Sign(jwt.MapClaims{"sub": "tom", "staff": true, "exp": 1}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := j.Verify(token)
	if err != nil {
		t.Fatalf("a token it signed itself was refused: %v", err)
	}
	user := &TokenUser{Subject: "tom", Claims: claims}
	if !user.IsStaff() {
		t.Error("the staff claim was lost")
	}
	if (&TokenUser{Claims: jwt.MapClaims{"staff": "true"}}).IsStaff() {
		t.Error("a staff claim that is not a boolean was taken as yes")
	}
	if expired, _ := j.Sign(jwt.MapClaims{"sub": "tom"}, -time.Minute); expired != "" {
		if _, err := j.Verify(expired); err == nil {
			t.Error("a token signed as already expired was accepted")
		}
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"keys":[]}`))
	}))
	defer server.Close()
	published, err := NewJWKS(t.Context(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := published.Sign(jwt.MapClaims{"sub": "tom"}, time.Hour); err == nil {
		t.Error("a JWT that only has public keys signed a token")
	}
}

func TestTokenUserIsNamedByItsEmailClaim(t *testing.T) {
	for _, c := range []struct {
		claims jwt.MapClaims
		want   string
	}{
		{jwt.MapClaims{"email": "maria@example.com", "preferred_username": "maria"}, "maria@example.com"},
		{jwt.MapClaims{"preferred_username": "maria"}, "maria"},
		{jwt.MapClaims{"email": 3}, "sub-1"},
		{jwt.MapClaims{}, "sub-1"},
	} {
		user := &TokenUser{Subject: "sub-1", Claims: c.claims}
		if got := gorf.Username(user); got != c.want {
			t.Errorf("%v: got %q, want %q", c.claims, got, c.want)
		}
	}
}
