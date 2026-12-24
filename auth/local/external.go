package local

import (
	"context"
	"errors"
	"slices"

	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/auth"
	"github.com/golang-jwt/jwt/v5"
)

// External says how the users of an outside provider are kept here.
type External struct {
	// EmailClaim is the claim that holds the user's email; "email" unless
	// set. A token without it gives a user known by their subject alone.
	EmailClaim string
	// GroupsClaim, if set, is a claim that lists the user's groups at the
	// provider, such as "cognito:groups" or "groups". At each sign-in the
	// user is put in the groups here that have those names, and taken out
	// of the others. Groups that do not exist here are not made.
	GroupsClaim string
}

// Accept gives everyone who signs in with tokens a user here, so that
// groups and permissions work for them as for users with a password.
// tokens are an outside provider's, from oidc.New or cognito.NewJWT.
//
// The first time someone signs in, a user is made for them, known by the
// token's issuer and subject; it has no password, is not staff and is in
// no group, until someone says otherwise in the admin. An account made
// inactive here is shut out, whatever the provider says.
//
//	google, _ := oidc.New(ctx, "https://accounts.google.com", clientID)
//	users.Accept(google, local.External{})
func (a *App) Accept(tokens *auth.JWT, options External) {
	if options.EmailClaim == "" {
		options.EmailClaim = "email"
	}
	tokens.LoadUser = func(ctx context.Context, claims jwt.MapClaims) (gorf.User, error) {
		return a.external(ctx, claims, options)
	}
}

func (a *App) external(ctx context.Context, claims jwt.MapClaims, options External) (gorf.User, error) {
	issuer, _ := claims.GetIssuer()
	subject, _ := claims.GetSubject()
	if subject == "" {
		return nil, gorf.ErrNotFound
	}
	// The issuer is part of who someone is: two providers may well hand
	// out the same subject.
	key := issuer + "|" + subject

	var found []User
	if err := a.db.WithContext(ctx).Where("subject = ?", key).Limit(1).Find(&found).Error; err != nil {
		return nil, err
	}
	var user *User
	if len(found) > 0 {
		user = &found[0]
	} else {
		email, _ := claims[options.EmailClaim].(string)
		email = normalize(email)
		// A user here with that email is someone else until proven
		// otherwise: the two are never joined on the email's say-so,
		// or signing up at a provider with another's address would be
		// a way into their account.
		if _, err := a.byEmail(ctx, email); email == "" || err == nil {
			email = key
		} else if !errors.Is(err, gorf.ErrNotFound) {
			return nil, err
		}
		user = &User{Email: email, Subject: &key, Active: true}
		if name, ok := claims["name"].(string); ok {
			user.Name = name
		}
		if err := a.Repo.Create(ctx, user); err != nil {
			return nil, err
		}
	}
	if !user.Active {
		return nil, gorf.ErrNotFound
	}
	if options.GroupsClaim != "" {
		if err := a.syncGroups(ctx, user, claims[options.GroupsClaim]); err != nil {
			return nil, err
		}
	}
	return user, a.grant(ctx, user)
}

// syncGroups makes the user's groups those the provider names, of the
// groups that exist here.
func (a *App) syncGroups(ctx context.Context, user *User, claim any) error {
	var named []string
	if list, ok := claim.([]any); ok {
		for _, item := range list {
			if name, ok := item.(string); ok {
				named = append(named, name)
			}
		}
	}
	known, err := a.groupNames(ctx)
	if err != nil {
		return err
	}
	groups := []string{}
	for _, name := range known {
		if slices.Contains(named, name) {
			groups = append(groups, name)
		}
	}
	if slices.Equal(groups, user.Groups) || (len(groups) == 0 && len(user.Groups) == 0) {
		return nil
	}
	user.Groups = groups
	return a.Repo.Update(ctx, user.ID(), user)
}
