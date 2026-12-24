package gorf_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/gormi"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type Account struct {
	gormi.Model
	First    string `json:"first" binding:"required"`
	Last     string `json:"last"`
	Balance  int    `json:"balance"`
	Password string `json:"password"`
	Note     string `json:"note"`
	Min      int    `json:"min"`
	Max      int    `json:"max"`
	Owner    string `json:"owner"`
}

func accounts(t *testing.T, serializer *gorf.Serializer[Account]) (*api, *gormi.Repository[Account]) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.sqlite")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Account{}); err != nil {
		t.Fatal(err)
	}
	repo := gormi.MustRepository[Account](db)
	app := &gorf.BaseApp{Title: "accounts", RoutesFunc: func(r *gorf.Router) {
		(&gorf.ViewSet[Account]{Repo: repo, Serializer: serializer}).Register(r, "/accounts")
	}}
	p, err := gorf.New(gorf.Settings{Authenticators: []gorf.Authenticator{tokenAuth{}}}, app)
	if err != nil {
		t.Fatal(err)
	}
	return &api{t: t, p: p}, repo
}

func full() *gorf.Serializer[Account] {
	return &gorf.Serializer[Account]{
		Exclude:   []string{"note"},
		ReadOnly:  []string{"balance", "owner"},
		WriteOnly: []string{"password"},
		Computed: map[string]func(*gin.Context, *Account) any{
			"name":   func(_ *gin.Context, a *Account) any { return strings.TrimSpace(a.First + " " + a.Last) },
			"is_own": func(c *gin.Context, a *Account) any { u, ok := gorf.CurrentUser(c); return ok && u.ID() == a.Owner },
		},
		Validate: func(c *gin.Context, a *Account) error {
			if a.Max < a.Min {
				return gorf.Invalid(map[string]string{"max": "must not be less than min"})
			}
			if user, ok := gorf.CurrentUser(c); ok && a.Owner == "" {
				a.Owner = user.ID()
			}
			return nil
		},
	}
}

func TestASerializerSaysWhatIsShownAndTaken(t *testing.T) {
	a, repo := accounts(t, full())
	status, made := a.do("POST", "/accounts",
		`{"first":"Ada","last":"Lovelace","balance":999,"password":"hunter2","note":"sneaked in","min":1,"max":5,"owner":"mallory"}`,
		"Authorization", "ada")
	if status != http.StatusCreated {
		t.Fatalf("got %d %v", status, made)
	}
	// Shown: the fields that may be seen, and the computed ones.
	for field, want := range map[string]any{"first": "Ada", "balance": float64(0), "owner": "ada", "name": "Ada Lovelace", "is_own": true} {
		if made[field] != want {
			t.Errorf("%s is shown as %v, want %v", field, made[field], want)
		}
	}
	for _, hidden := range []string{"password", "note"} {
		if _, shown := made[hidden]; shown {
			t.Errorf("%s is shown", hidden)
		}
	}
	// Stored: what was taken. The password was; the balance, owner and note were not.
	stored, err := repo.Get(t.Context(), "1")
	if err != nil || stored.Password != "hunter2" || stored.Balance != 0 || stored.Note != "" || stored.Owner != "ada" {
		t.Fatalf("stored %+v, %v", stored, err)
	}

	// What a client cannot send survives its changes, a replacement too.
	stored.Balance, stored.Note = 50, "kept by staff"
	if err := repo.Update(t.Context(), "1", stored); err != nil {
		t.Fatal(err)
	}
	status, replaced := a.do("PUT", "/accounts/1", `{"first":"Augusta","min":1,"max":2,"balance":1,"note":"x"}`, "Authorization", "ada")
	if status != http.StatusOK || replaced["name"] != "Augusta" || replaced["balance"] != float64(50) {
		t.Fatalf("got %d %v", status, replaced)
	}
	stored, _ = repo.Get(t.Context(), "1")
	if stored.Note != "kept by staff" || stored.Balance != 50 || stored.Owner != "ada" {
		t.Errorf("after a replacement: %+v", stored)
	}
	// A replacement empties a write-only field that was not sent, as it does any field.
	if stored.Password != "" {
		t.Errorf("the password survived a replacement that did not send one: %q", stored.Password)
	}

	// The same on every way an object is shown.
	_, list := a.do("GET", "/accounts", "", "Authorization", "someone else")
	first := list["results"].([]any)[0].(map[string]any)
	if first["name"] != "Augusta" || first["is_own"] != false || first["password"] != nil || first["note"] != nil {
		t.Errorf("in the list: %v", first)
	}
	_, one := a.do("GET", "/accounts/1", "")
	if one["name"] != "Augusta" || one["note"] != nil {
		t.Errorf("retrieved: %v", one)
	}
}

func TestASerializerChecksTheWholeObject(t *testing.T) {
	a, _ := accounts(t, full())
	status, reply := a.do("POST", "/accounts", `{"first":"Ada","min":5,"max":1}`)
	fields, _ := reply["fields"].(map[string]any)
	if status != http.StatusBadRequest || fields["max"] != "must not be less than min" {
		t.Fatalf("got %d %v", status, reply)
	}
	// A field's own rules come first.
	status, reply = a.do("POST", "/accounts", `{"min":5,"max":1}`)
	fields, _ = reply["fields"].(map[string]any)
	if status != http.StatusBadRequest || fields["first"] != "is required" || fields["max"] != nil {
		t.Fatalf("got %d %v", status, reply)
	}
	// A change is checked as the object it would make.
	if status, _ := a.do("POST", "/accounts", `{"first":"Ada","min":1,"max":5}`); status != http.StatusCreated {
		t.Fatal(status)
	}
	if status, _ := a.do("PATCH", "/accounts/1", `{"min":9}`); status != http.StatusBadRequest {
		t.Errorf("a change that breaks the rule: got %d", status)
	}
	if status, _ := a.do("PATCH", "/accounts/1", `{"max":9}`); status != http.StatusOK {
		t.Errorf("a change that keeps the rule: got %d", status)
	}
}

func TestFieldsKeepTheModelsOrder(t *testing.T) {
	a, _ := accounts(t, &gorf.Serializer[Account]{
		Fields:   []string{"last", "id", "first"},
		Computed: map[string]func(*gin.Context, *Account) any{"z": func(*gin.Context, *Account) any { return 1 }, "a": func(*gin.Context, *Account) any { return nil }},
	})
	req := httptest.NewRequest("POST", "/accounts", strings.NewReader(`{"first":"Ada","last":"Lovelace","balance":7}`))
	w := httptest.NewRecorder()
	a.p.ServeHTTP(w, req)
	if got, want := strings.TrimSpace(w.Body.String()), `{"id":1,"first":"Ada","last":"Lovelace","a":null,"z":1}`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestTheDocumentFollowsTheSerializer(t *testing.T) {
	a, _ := accounts(t, full())
	_, doc := a.do("GET", "/openapi.json", "")
	schema := doc["components"].(map[string]any)["schemas"].(map[string]any)["Account"].(map[string]any)
	got, _ := json.Marshal(schema["properties"])
	var properties map[string]map[string]any
	_ = json.Unmarshal(got, &properties)
	if _, there := properties["note"]; there {
		t.Error("an excluded field is in the document")
	}
	if properties["password"]["writeOnly"] != true || properties["balance"]["readOnly"] != true || properties["name"]["readOnly"] != true {
		t.Errorf("password %v, balance %v, name %v", properties["password"], properties["balance"], properties["name"])
	}
	if properties["first"]["readOnly"] != nil || properties["first"]["writeOnly"] != nil {
		t.Errorf("a plain field is described as %v", properties["first"])
	}
}

func TestASerializerSetUpWronglyIsFoundAtStartup(t *testing.T) {
	compute := map[string]func(*gin.Context, *Account) any{"first": func(*gin.Context, *Account) any { return 1 }}
	for name, s := range map[string]*gorf.Serializer[Account]{
		"Fields naming a field the model lacks":    {Fields: []string{"colour"}},
		"Exclude naming a field the model lacks":   {Exclude: []string{"colour"}},
		"ReadOnly naming a field the model lacks":  {ReadOnly: []string{"colour"}},
		"WriteOnly naming a field the model lacks": {WriteOnly: []string{"colour"}},
		"a field both read-only and write-only":    {ReadOnly: []string{"last"}, WriteOnly: []string{"last"}},
		"a write-only field tagged read-only":      {WriteOnly: []string{"id"}},
		"a computed field the model already has":   {Computed: compute},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s was accepted", name)
				}
			}()
			accounts(t, s)
		}()
	}
}

func TestAComputedFieldThatCannotBeWrittenFailsTheRequest(t *testing.T) {
	a, _ := accounts(t, &gorf.Serializer[Account]{
		Computed: map[string]func(*gin.Context, *Account) any{"broken": func(*gin.Context, *Account) any { return make(chan int) }},
	})
	if status, _ := a.do("POST", "/accounts", `{"first":"Ada"}`); status != http.StatusInternalServerError {
		t.Errorf("got %d", status)
	}
	if status, _ := a.do("GET", "/accounts", ""); status != http.StatusInternalServerError {
		t.Errorf("the list: got %d", status)
	}
}
