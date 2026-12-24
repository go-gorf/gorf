// Package cognito signs users in with an Amazon Cognito user pool: an app
// with a login route, and a JWT authenticator for the tokens it hands out.
package cognito

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	cip "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
	"github.com/gin-gonic/gin"
	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/auth"
	"github.com/go-gorf/gorf/auth/oidc"
)

// Issuer is who a user pool's tokens say they are from.
func Issuer(region, userPool string) string {
	return fmt.Sprintf("https://cognito-idp.%s.amazonaws.com/%s", region, userPool)
}

// JWKSURL is where a user pool publishes the keys its tokens are signed with.
func JWKSURL(region, userPool string) string {
	return Issuer(region, userPool) + "/.well-known/jwks.json"
}

// NewJWT returns an authenticator for the tokens of a user pool. A user
// pool is an OpenID Connect provider, so this is oidc.New with the pool's
// address. clientID is the pool's app client: give it to accept only id
// tokens meant for that client, or leave it empty to accept the pool's
// access tokens, which name no audience.
func NewJWT(ctx context.Context, region, userPool, clientID string) (*auth.JWT, error) {
	return oidc.New(ctx, Issuer(region, userPool), clientID)
}

// Client is the one call to Cognito that signing in needs. The AWS SDK's
// client is one.
type Client interface {
	InitiateAuth(ctx context.Context, in *cip.InitiateAuthInput, options ...func(*cip.Options)) (*cip.InitiateAuthOutput, error)
}

// App is a gorf app that serves POST /auth/login: an email and a password
// in, the user pool's tokens out. The pool's app client must allow the
// USER_PASSWORD_AUTH flow.
type App struct {
	Client Client
	// ClientID is the id of the user pool's app client.
	ClientID string
	// Path is where the login route is served; "/auth/login" unless set.
	Path string
}

// NewApp returns the app with an AWS client for the region, signed in the
// way the AWS SDK finds by default.
func NewApp(ctx context.Context, region, clientID string) (*App, error) {
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("cognito: loading the AWS configuration: %w", err)
	}
	return &App{Client: cip.NewFromConfig(cfg), ClientID: clientID}, nil
}

// Name implements gorf.App.
func (a *App) Name() string { return "cognito" }

// Setup implements gorf.App.
func (a *App) Setup(*gorf.Project) error {
	if a.Client == nil {
		return errors.New("cognito: the app has no Client")
	}
	if a.ClientID == "" {
		return errors.New("cognito: the app has no ClientID")
	}
	return nil
}

// Routes implements gorf.App.
func (a *App) Routes(r *gorf.Router) {
	path := a.Path
	if path == "" {
		path = "/auth/login"
	}
	r.POST(path, a.login)
}

// LoginInput is the body of a login request.
type LoginInput struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// Tokens is what a login answers with.
type Tokens struct {
	TokenType    string `json:"token_type"`
	ExpiresIn    int32  `json:"expires_in"`
	AccessToken  string `json:"access_token"`
	IDToken      string `json:"id_token,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
}

func (a *App) login(c *gin.Context) {
	var in LoginInput
	if err := c.ShouldBindJSON(&in); err != nil {
		gorf.Fail(c, gorf.BadRequest("email and password are required"))
		return
	}
	out, err := a.Client.InitiateAuth(c.Request.Context(), &cip.InitiateAuthInput{
		AuthFlow: types.AuthFlowTypeUserPasswordAuth,
		ClientId: aws.String(a.ClientID),
		AuthParameters: map[string]string{
			"USERNAME": in.Email,
			"PASSWORD": in.Password,
		},
	})
	if err != nil {
		gorf.Fail(c, loginError(err))
		return
	}
	// Cognito answers without tokens when it wants something more first,
	// such as a new password or a code.
	if out.AuthenticationResult == nil {
		gorf.Fail(c, gorf.Forbidden("signing in needs another step: "+string(out.ChallengeName)))
		return
	}
	result := out.AuthenticationResult
	c.JSON(http.StatusOK, Tokens{
		TokenType:    aws.ToString(result.TokenType),
		ExpiresIn:    result.ExpiresIn,
		AccessToken:  aws.ToString(result.AccessToken),
		IDToken:      aws.ToString(result.IdToken),
		RefreshToken: aws.ToString(result.RefreshToken),
	})
}

// loginError answers a wrong email and a wrong password alike, so that a
// login does not tell which emails have an account.
func loginError(err error) error {
	var wrong *types.NotAuthorizedException
	var unknown *types.UserNotFoundException
	var unconfirmed *types.UserNotConfirmedException
	switch {
	case errors.As(err, &wrong), errors.As(err, &unknown):
		return gorf.Unauthorized("wrong email or password")
	case errors.As(err, &unconfirmed):
		return gorf.Forbidden("the account is not confirmed yet")
	}
	return err
}
