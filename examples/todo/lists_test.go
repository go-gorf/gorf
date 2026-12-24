package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/auth"
	"github.com/go-gorf/gorf/auth/local"
	"github.com/go-gorf/gorf/dynamo"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// site is the example started over one of its stores, with its seed data.
type site struct {
	t     *testing.T
	users *local.App
	st    stores
	serve http.Handler
}

// eachStore runs a test on SQLite and on DynamoDB (the stand-in that is
// in memory): the example is the same project on both.
func eachStore(t *testing.T, cfg config, test func(t *testing.T, s *site)) {
	gin.SetMode(gin.TestMode)
	cfg.Secret = []byte("the-example's-test-secret-32-bytes!")
	for _, name := range []string{"sqlite", "dynamodb"} {
		t.Run(name, func(t *testing.T) {
			st := dynamoStores(dynamo.NewMemory())
			if name == "sqlite" {
				db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "todo.sqlite")), &gorm.Config{Logger: logger.Discard})
				if err != nil {
					t.Fatal(err)
				}
				if st, err = gormStores(db); err != nil {
					t.Fatal(err)
				}
			}
			p, users, err := newProject(st, cfg)
			if err != nil {
				t.Fatal(err)
			}
			if err := seed(t.Context(), users, st); err != nil {
				t.Fatal(err)
			}
			test(t, &site{t: t, users: users, st: st, serve: p})
		})
	}
}

// do sends a request, as whoever the token is of, and returns the status
// and the reply.
func (s *site) do(method, path, body, token string) (int, map[string]any) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	s.serve.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// user makes a user, puts them in the groups, and returns their token.
func (s *site) user(email string, groups ...string) string {
	s.t.Helper()
	ctx := s.t.Context()
	if _, err := s.users.CreateUser(ctx, email, "a long password", false); err != nil {
		s.t.Fatal(err)
	}
	for _, group := range groups {
		if err := s.users.AddToGroup(ctx, email, group); err != nil {
			s.t.Fatal(err)
		}
	}
	token, err := s.users.Login(ctx, email, "a long password")
	if err != nil {
		s.t.Fatal(err)
	}
	return token
}

func results(reply map[string]any) int {
	list, _ := reply["results"].([]any)
	return len(list)
}

func field(reply map[string]any, name string) any {
	fields, _ := reply["fields"].(map[string]any)
	return fields[name]
}

// What a user may do to lists comes from their groups, and which lists
// from who they are.
func TestListsAreForTheirOwners(t *testing.T) {
	eachStore(t, config{MaxLists: 2}, func(t *testing.T, s *site) {
		member, other := s.user("member@example.com", "members"), s.user("other@example.com", "members")
		reader, stranger := s.user("reader@example.com", "readers"), s.user("stranger@example.com")

		// Permissions: no user, no group, and a group that only reads.
		if status, _ := s.do("GET", "/api/lists", "", ""); status != http.StatusUnauthorized {
			t.Errorf("lists for nobody: got %d", status)
		}
		if status, _ := s.do("GET", "/api/lists", "", stranger); status != http.StatusForbidden {
			t.Errorf("lists for a user in no group: got %d", status)
		}
		if status, _ := s.do("POST", "/api/lists", `{"name":"Mine"}`, reader); status != http.StatusForbidden {
			t.Errorf("a reader making a list: got %d", status)
		}
		status, made := s.do("POST", "/api/lists", `{"name":"Home","owner":"someone else"}`, member)
		if status != http.StatusCreated || made["owner"] == "someone else" || made["owner"] == "" {
			t.Fatalf("a member making a list: got %d %v", status, made)
		}
		home := "/api/lists/" + toJSON(made["id"])

		// Scope: a list is there for its owner and for nobody else.
		if status, mine := s.do("GET", "/api/lists", "", member); status != http.StatusOK || results(mine) != 1 {
			t.Errorf("the owner's lists: got %d %v", status, mine)
		}
		for name, token := range map[string]string{"another member": other, "a reader": reader} {
			if status, theirs := s.do("GET", "/api/lists", "", token); status != http.StatusOK || results(theirs) != 0 {
				t.Errorf("the lists of %s: got %d %v", name, status, theirs)
			}
			if status, _ := s.do("GET", home, "", token); status != http.StatusNotFound {
				t.Errorf("%s reading the list: got %d", name, status)
			}
		}
		if status, _ := s.do("DELETE", home, "", other); status != http.StatusNotFound {
			t.Errorf("another member deleting the list: got %d", status)
		}
		// A superuser sees every list.
		root, err := s.users.CreateUser(t.Context(), "admin@example.com", "a long password", true)
		if err != nil {
			t.Fatal(err)
		}
		root.Superuser = true
		if err := s.st.Users.Users.Update(t.Context(), root.ID(), root); err != nil {
			t.Fatal(err)
		}
		admin, _ := s.users.Login(t.Context(), "admin@example.com", "a long password")
		if status, all := s.do("GET", "/api/lists", "", admin); status != http.StatusOK || results(all) != 1 {
			t.Errorf("a superuser's lists: got %d %v", status, all)
		}

		// The project's own setting: two lists each, and no more.
		if status, _ := s.do("POST", "/api/lists", `{"name":"Work"}`, member); status != http.StatusCreated {
			t.Fatalf("a second list: got %d", status)
		}
		if status, refused := s.do("POST", "/api/lists", `{"name":"Garden"}`, member); status != http.StatusBadRequest || field(refused, "name") == nil {
			t.Errorf("a third list: got %d %v", status, refused)
		}
		if status, _ := s.do("POST", "/api/lists", `{"name":"Theirs"}`, other); status != http.StatusCreated {
			t.Errorf("the limit is each user's own: got %d", status)
		}

		// A todo goes in a list of its maker's, and in no other.
		in := `{"title":"Water the plants","list":` + toJSON(made["id"]) + `}`
		if status, reply := s.do("POST", "/api/todos", in, member); status != http.StatusCreated {
			t.Fatalf("a todo in the owner's list: got %d %v", status, reply)
		}
		if status, refused := s.do("POST", "/api/todos", in, other); status != http.StatusBadRequest || field(refused, "list") == nil {
			t.Errorf("a todo in someone else's list: got %d %v", status, refused)
		}
		done := `{"title":"Buy soil","done":true,"list":` + toJSON(made["id"]) + `}`
		late := `{"title":"Repot","due":"2020-01-01T00:00:00Z","list":` + toJSON(made["id"]) + `}`
		for _, body := range []string{done, late} {
			if status, _ := s.do("POST", "/api/todos", body, member); status != http.StatusCreated {
				t.Fatalf("creating %s: got %d", body, status)
			}
		}
		if status, listed := s.do("GET", "/api/todos?list="+toJSON(made["id"]), "", ""); status != http.StatusOK || results(listed) != 3 {
			t.Errorf("the list's todos: got %d %v", status, listed)
		}

		// The route that is no ViewSet, and its errors.
		status, summary := s.do("GET", home+"/summary", "", member)
		if status != http.StatusOK || summary["list"] != "Home" || summary["open"] != 2.0 || summary["done"] != 1.0 || summary["overdue"] != 1.0 {
			t.Errorf("the summary: got %d %v", status, summary)
		}
		if status, reply := s.do("GET", home+"/summary", "", other); status != http.StatusNotFound || reply["status"] != 404.0 {
			t.Errorf("the summary of someone else's list: got %d %v", status, reply)
		}
		if status, reply := s.do("GET", "/api/lists/home/summary", "", member); status != http.StatusNotFound || reply["message"] != "no such list" {
			t.Errorf("the summary of no list: got %d %v", status, reply)
		}
		if status, _ := s.do("GET", home+"/summary", "", stranger); status != http.StatusForbidden {
			t.Errorf("the summary for a user in no group: got %d", status)
		}
	})
}

func TestANewProjectHasSomethingToLookAt(t *testing.T) {
	eachStore(t, config{}, func(t *testing.T, s *site) {
		// Seeding again adds nothing.
		if err := seed(t.Context(), s.users, s.st); err != nil {
			t.Fatal(err)
		}
		if status, todos := s.do("GET", "/api/todos", "", ""); status != http.StatusOK || results(todos) != 4 {
			t.Errorf("the first todos: got %d %v", status, todos)
		}
		names, err := s.st.Users.Groups.List(t.Context(), gorf.Query{})
		if err != nil || len(names.Items) != len(groups) {
			t.Errorf("the first groups: %d, %v", len(names.Items), err)
		}
	})
}

// Someone who signs in at an outside provider is a user here too, in
// the groups the provider names.
func TestUsersOfAnOutsideProviderAreLetIn(t *testing.T) {
	provider, err := auth.NewHMAC([]byte("the-outside-provider's-own-secret-key"))
	if err != nil {
		t.Fatal(err)
	}
	eachStore(t, config{Provider: provider}, func(t *testing.T, s *site) {
		token, err := provider.Sign(jwt.MapClaims{
			"iss": "https://id.example", "sub": "maria", "email": "maria@example.com", "groups": []string{"members"},
		}, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if status, made := s.do("POST", "/api/lists", `{"name":"Hers"}`, token); status != http.StatusCreated {
			t.Fatalf("a list made by an outside user: got %d %v", status, made)
		}
		if status, mine := s.do("GET", "/api/lists", "", token); status != http.StatusOK || results(mine) != 1 {
			t.Errorf("her lists: got %d %v", status, mine)
		}
	})
}

func TestTheStoreIsChosenByName(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := chosenStores(t.Context(), "sqlite"); err != nil {
		t.Errorf("sqlite: %v", err)
	}
	if _, err := chosenStores(t.Context(), "mongodb"); err == nil {
		t.Error("a store the example does not have was accepted")
	}
}
