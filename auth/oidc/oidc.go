// Package oidc signs requests in with the tokens of any OpenID Connect
// provider: Google, Auth0, Keycloak, Okta, Microsoft Entra, Amazon Cognito
// and the rest. The provider says where its keys are, so its address is
// all that is needed.
//
//	tokens, err := oidc.New(ctx, "https://accounts.google.com", clientID)
package oidc

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-gorf/gorf/auth"
)

// discovery is the part of a provider's description that is used here.
type discovery struct {
	Issuer  string `json:"issuer"`
	JWKSURI string `json:"jwks_uri"`
}

// New returns an authenticator for the tokens of the provider at issuer.
// It reads the provider's description from
// issuer/.well-known/openid-configuration, fetches its keys, and checks
// each token's signature, expiry and issuer.
//
// audience is who the tokens must be meant for, usually the client id of
// your application. Leave it empty only for a provider whose tokens carry
// none, such as Cognito's access tokens: without it a token the provider
// signed for some other application is accepted too.
func New(ctx context.Context, issuer, audience string) (*auth.JWT, error) {
	address, err := url.Parse(issuer)
	if err != nil || (address.Scheme != "https" && address.Scheme != "http") || address.Host == "" {
		return nil, fmt.Errorf("oidc: %q is not a provider's address", issuer)
	}

	ctxFetch, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctxFetch, http.MethodGet,
		strings.TrimRight(issuer, "/")+"/.well-known/openid-configuration", nil)
	if err != nil {
		return nil, err
	}
	reply, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("oidc: asking the provider about itself: %w", err)
	}
	defer reply.Body.Close()
	if reply.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("oidc: the provider answered %s when asked about itself", reply.Status)
	}
	var found discovery
	if err := json.NewDecoder(reply.Body).Decode(&found); err != nil {
		return nil, fmt.Errorf("oidc: the provider's description is not JSON: %w", err)
	}
	// A description that names another issuer is not this provider's.
	if strings.TrimRight(found.Issuer, "/") != strings.TrimRight(issuer, "/") {
		return nil, fmt.Errorf("oidc: asked %q, which says it is %q", issuer, found.Issuer)
	}
	if found.JWKSURI == "" {
		return nil, fmt.Errorf("oidc: the provider does not say where its keys are")
	}

	tokens, err := auth.NewJWKS(ctx, found.JWKSURI)
	if err != nil {
		return nil, err
	}
	tokens.Issuer = found.Issuer
	tokens.Audience = audience
	return tokens, nil
}
