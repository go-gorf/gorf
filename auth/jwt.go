// Package auth signs requests in by the JSON Web Token they carry.
//
// A JWT is a gorf.Authenticator: give it to gorf.Settings.Authenticators
// and say with permissions, such as gorf.IsAuthenticated, what needs a
// signed-in user.
package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/gin-gonic/gin"
	"github.com/go-gorf/gorf"
	"github.com/golang-jwt/jwt/v5"
)

// JWT checks the bearer token of a request. Make one with NewHMAC or
// NewJWKS, then set the exported fields as needed. It keeps nothing about
// a request, so one JWT serves all of them at once.
type JWT struct {
	// Issuer and Audience, when set, must be the token's own.
	Issuer   string
	Audience string
	// Leeway is how far the clocks of whoever signed the token and of
	// this server may differ.
	Leeway time.Duration
	// LoadUser turns a token's claims into the user. Without one the user
	// is a TokenUser, known by the token's subject. Return gorf.ErrNotFound
	// for a subject there is no user for.
	LoadUser func(ctx context.Context, claims jwt.MapClaims) (gorf.User, error)

	keyfunc jwt.Keyfunc
	methods []string
	// secret is set by NewHMAC only: with it this server can sign tokens
	// as well as check them.
	secret []byte
}

// TokenUser is a user of whom only the token is known.
type TokenUser struct {
	Subject string
	Claims  jwt.MapClaims
}

// ID returns the token's subject.
func (u *TokenUser) ID() string { return u.Subject }

// Username is the token's email or preferred_username claim, if it has
// one, so that a person is shown by a name they know.
func (u *TokenUser) Username() string {
	for _, claim := range []string{"email", "preferred_username"} {
		if name, ok := u.Claims[claim].(string); ok && name != "" {
			return name
		}
	}
	return ""
}

// IsStaff reports whether the token carries the claim "staff": true, which
// lets its user into the admin. Only whoever signs the tokens can set it.
func (u *TokenUser) IsStaff() bool {
	staff, _ := u.Claims["staff"].(bool)
	return staff
}

// NewHMAC checks tokens signed with a secret this server shares with
// whoever signs them (HS256, HS384, HS512). The secret needs 32 bytes or
// more: a shorter one can be guessed.
func NewHMAC(secret []byte) (*JWT, error) {
	if len(secret) < 32 {
		return nil, errors.New("auth: the secret needs at least 32 bytes")
	}
	return &JWT{
		keyfunc: func(*jwt.Token) (any, error) { return secret, nil },
		methods: []string{"HS256", "HS384", "HS512"},
		secret:  secret,
	}, nil
}

// Sign makes a token with these claims, good for the given time, that
// this JWT will accept. Only a JWT made with NewHMAC can sign: with
// published keys the private half is somewhere else.
func (j *JWT) Sign(claims jwt.MapClaims, validFor time.Duration) (string, error) {
	if j.secret == nil {
		return "", errors.New("auth: only a JWT made with NewHMAC can sign tokens")
	}
	all := jwt.MapClaims{}
	for name, value := range claims {
		all[name] = value
	}
	now := time.Now()
	all["iat"] = now.Unix()
	all["exp"] = now.Add(validFor).Unix()
	if j.Issuer != "" {
		all["iss"] = j.Issuer
	}
	if j.Audience != "" {
		all["aud"] = j.Audience
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, all).SignedString(j.secret)
}

// NewJWKS checks tokens signed with a private key whose public half is
// published as a JSON Web Key Set at url, as identity providers do. The
// keys are fetched once and kept, and fetched again when a token names a
// key that is not among them; they are no longer refreshed once ctx ends.
func NewJWKS(ctx context.Context, url string) (*JWT, error) {
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
		return nil, fmt.Errorf("auth: %q is not an address to fetch keys from", url)
	}
	keys, err := keyfunc.NewDefaultCtx(ctx, []string{url})
	if err != nil {
		return nil, fmt.Errorf("auth: fetching the keys: %w", err)
	}
	return &JWT{
		keyfunc: keys.Keyfunc,
		methods: []string{"RS256", "RS384", "RS512", "ES256", "ES384", "ES512", "PS256", "PS384", "PS512", "EdDSA"},
	}, nil
}

// Authenticate implements gorf.Authenticator. A request with no bearer
// token is nobody's; one with a token that does not hold is refused.
func (j *JWT) Authenticate(c *gin.Context) (gorf.User, error) {
	scheme, token, found := strings.Cut(c.GetHeader("Authorization"), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return nil, nil
	}
	claims, err := j.Verify(strings.TrimSpace(token))
	if err != nil {
		return nil, err
	}
	if j.LoadUser != nil {
		user, err := j.LoadUser(c.Request.Context(), claims)
		if errors.Is(err, gorf.ErrNotFound) || (err == nil && user == nil) {
			return nil, gorf.Unauthorized("there is no user for this token")
		}
		return user, err
	}
	subject, _ := claims.GetSubject()
	if subject == "" {
		return nil, gorf.Unauthorized("the token names no subject")
	}
	return &TokenUser{Subject: subject, Claims: claims}, nil
}

// Verify checks a token's signature, that it has not expired, and its
// issuer and audience when those are set, and returns its claims. The
// error does not say which check failed: that would only help a forger.
func (j *JWT) Verify(token string) (jwt.MapClaims, error) {
	options := []jwt.ParserOption{
		jwt.WithValidMethods(j.methods),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(j.Leeway),
	}
	if j.Issuer != "" {
		options = append(options, jwt.WithIssuer(j.Issuer))
	}
	if j.Audience != "" {
		options = append(options, jwt.WithAudience(j.Audience))
	}
	claims := jwt.MapClaims{}
	parsed, err := jwt.ParseWithClaims(token, claims, j.keyfunc, options...)
	if err != nil || parsed == nil || !parsed.Valid {
		return nil, gorf.Unauthorized("invalid or expired token")
	}
	return claims, nil
}
