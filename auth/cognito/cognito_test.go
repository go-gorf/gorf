package cognito

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	cip "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
	"github.com/gin-gonic/gin"
	"github.com/go-gorf/gorf"
)

// pool is a user pool with one user.
type pool struct{ clientID string }

func (p *pool) InitiateAuth(_ context.Context, in *cip.InitiateAuthInput, _ ...func(*cip.Options)) (*cip.InitiateAuthOutput, error) {
	p.clientID = aws.ToString(in.ClientId)
	switch in.AuthParameters["USERNAME"] + ":" + in.AuthParameters["PASSWORD"] {
	case "tom@example.com:right":
		return &cip.InitiateAuthOutput{AuthenticationResult: &types.AuthenticationResultType{
			TokenType: aws.String("Bearer"), ExpiresIn: 3600, AccessToken: aws.String("access"),
		}}, nil
	case "new@example.com:right":
		return &cip.InitiateAuthOutput{ChallengeName: types.ChallengeNameTypeNewPasswordRequired}, nil
	case "tom@example.com:wrong":
		return nil, &types.NotAuthorizedException{}
	case "down@example.com:right":
		return nil, errors.New("connection refused to 10.0.0.1")
	}
	return nil, &types.UserNotFoundException{}
}

func TestLogin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	users := &pool{}
	p, err := gorf.New(gorf.Settings{}, &App{Client: users, ClientID: "client-1"})
	if err != nil {
		t.Fatal(err)
	}
	login := func(body string) (int, map[string]any) {
		req := httptest.NewRequest("POST", "/auth/login", strings.NewReader(body))
		w := httptest.NewRecorder()
		p.ServeHTTP(w, req)
		var reply map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &reply)
		return w.Code, reply
	}

	status, reply := login(`{"email":"tom@example.com","password":"right"}`)
	if status != http.StatusOK || reply["access_token"] != "access" || reply["expires_in"] != float64(3600) {
		t.Fatalf("a right password: got %d %v", status, reply)
	}
	if users.clientID != "client-1" {
		t.Fatalf("Cognito was asked as client %q", users.clientID)
	}

	_, wrong := login(`{"email":"tom@example.com","password":"wrong"}`)
	status, unknown := login(`{"email":"nobody@example.com","password":"x"}`)
	if status != http.StatusUnauthorized || wrong["message"] != unknown["message"] {
		t.Fatalf("a wrong password and an unknown email must look alike: %v, %v", wrong, unknown)
	}
	if status, _ := login(`{"email":"new@example.com","password":"right"}`); status != http.StatusForbidden {
		t.Fatalf("a challenge: got %d", status)
	}
	if status, _ := login(`{"email":"tom@example.com"}`); status != http.StatusBadRequest {
		t.Fatalf("no password: got %d", status)
	}
	status, reply = login(`{"email":"down@example.com","password":"right"}`)
	if status != http.StatusInternalServerError || strings.Contains(reply["message"].(string), "10.0.0.1") {
		t.Fatalf("Cognito unreachable: got %d %v", status, reply)
	}
}

func TestAppNeedsItsSettings(t *testing.T) {
	if _, err := gorf.New(gorf.Settings{}, &App{ClientID: "c"}); err == nil {
		t.Fatal("an app with no client was accepted")
	}
	if _, err := gorf.New(gorf.Settings{}, &App{Client: &pool{}}); err == nil {
		t.Fatal("an app with no client id was accepted")
	}
}

func TestAddresses(t *testing.T) {
	if got := JWKSURL("eu-north-1", "pool_1"); got != "https://cognito-idp.eu-north-1.amazonaws.com/pool_1/.well-known/jwks.json" {
		t.Fatal(got)
	}
}

func TestNewAppHasAClientForTheRegion(t *testing.T) {
	// Keep the AWS SDK away from this machine's own configuration.
	t.Setenv("AWS_CONFIG_FILE", "/nonexistent")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", "/nonexistent")
	app, err := NewApp(t.Context(), "eu-north-1", "client-id")
	if err != nil {
		t.Fatal(err)
	}
	if app.Client == nil || app.ClientID != "client-id" || app.Name() != "cognito" {
		t.Errorf("got %+v", app)
	}
	if err := app.Setup(nil); err != nil {
		t.Errorf("the app is not ready to use: %v", err)
	}
}
