package gorf_test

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
	"github.com/go-gorf/gorf/gormi"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Gadget has a field of every kind the framework tells apart.
type Gadget struct {
	gormi.Model
	Name   string            `json:"name" binding:"required"`
	Email  string            `json:"email" binding:"omitempty,email"`
	Size   string            `json:"size" binding:"omitempty,oneof=small large"`
	Code   string            `json:"code" binding:"omitempty,len=3"`
	Serial string            `json:"serial" binding:"omitempty,alphanum"`
	Level  int8              `json:"level" binding:"omitempty,gte=1,lte=9"`
	Stock  uint              `json:"stock"`
	Weight float64           `json:"weight"`
	Active bool              `json:"active"`
	MadeAt *time.Time        `json:"made_at"`
	Tags   []string          `json:"tags" gorm:"serializer:json"`
	Meta   map[string]string `json:"meta" gorm:"serializer:json"`
	Data   []byte            `json:"data"`
}

func gadgets(t *testing.T) *api {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.sqlite")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Gadget{}); err != nil {
		t.Fatal(err)
	}
	app := &gorf.BaseApp{Title: "gadgets", Info: "Things with every kind of field", RoutesFunc: func(r *gorf.Router) {
		(&gorf.ViewSet[Gadget]{
			Repo:         gormi.MustRepository[Gadget](db),
			FilterFields: []string{"name", "active", "level", "stock", "weight", "made_at"},
		}).Register(r, "/gadgets")
	}}
	p, err := gorf.New(gorf.Settings{Title: "Gadgets"}, app)
	if err != nil {
		t.Fatal(err)
	}
	return &api{t: t, p: p}
}

func TestEachRuleSaysWhatItWants(t *testing.T) {
	a := gadgets(t)
	for body, want := range map[string]map[string]string{
		`{"name":"A","email":"x","size":"huge","code":"1","serial":"a b","level":12}`: {
			"email": "must be an email address", "size": "must be one of: small large",
			"code": "must satisfy len=3", "serial": "must satisfy alphanum", "level": "must be at most 9",
		},
		`{"name":"A","level":-1}`:       {"level": "must be at least 1"},
		`{"level":2}`:                   {"name": "is required"},
		`{"name":5}`:                    {"name": "must be a string"},
		`{"name":"A","active":"yes"}`:   {"active": "must be a boolean"},
		`{"name":"A","stock":"many"}`:   {"stock": "must be a number"},
		`{"name":"A","tags":5}`:         {"tags": "must be a list"},
		`{"name":"A","meta":"nothing"}`: {"meta": "must be an object"},
	} {
		status, reply := a.do("POST", "/gadgets", body)
		fields, _ := reply["fields"].(map[string]any)
		if status != http.StatusBadRequest || len(fields) != len(want) {
			t.Errorf("%s: got %d %v", body, status, reply)
			continue
		}
		for field, message := range want {
			if fields[field] != message {
				t.Errorf("%s: %s is %q, want %q", body, field, fields[field], message)
			}
		}
	}
	// A time written wrongly is said to be that, not bad JSON nor "an
	// object". Go's decoder names the field in some versions and not in
	// others, so the reply does where it can.
	for _, body := range []string{`{"name":"A","made_at":"yesterday"}`, `{"name":"A","made_at":5}`} {
		status, reply := a.do("POST", "/gadgets", body)
		message, _ := reply["message"].(string)
		fields, _ := reply["fields"].(map[string]any)
		field, _ := fields["made_at"].(string)
		if status != http.StatusBadRequest || !(strings.Contains(message, "a time in the body") || strings.Contains(field, "must be a time")) {
			t.Errorf("%s: got %d %v", body, status, reply)
		}
	}
	for name, body := range map[string]string{"no body": "", "not JSON": "{name"} {
		if status, reply := a.do("POST", "/gadgets", body); status != http.StatusBadRequest || reply["fields"] != nil {
			t.Errorf("%s: got %d %v", name, status, reply)
		}
	}
}

func TestFiltersAreReadAsTheFieldsOwnType(t *testing.T) {
	a := gadgets(t)
	made := "2026-01-02T15:04:05Z"
	for _, body := range []string{
		`{"name":"A","active":true,"level":1,"stock":2,"weight":1.5,"made_at":"` + made + `"}`,
		`{"name":"B","active":false,"level":2,"stock":0,"weight":0.5}`,
	} {
		if status, reply := a.do("POST", "/gadgets", body); status != http.StatusCreated {
			t.Fatalf("creating %s: got %d %v", body, status, reply)
		}
	}
	for query, want := range map[string]float64{
		"active=true": 1, "active=false": 1, "level=2": 1, "stock=2": 1, "weight=1.5": 1, "name=B": 1,
		"made_at=" + made: 1, "level=7": 0, "active=true&level=1&stock=2&weight=1.5&name=A": 1, "active=true&name=B": 0,
	} {
		if status, reply := a.do("GET", "/gadgets?"+query, ""); status != http.StatusOK || reply["count"] != want {
			t.Errorf("%s: got %d with %v, want %v", query, status, reply["count"], want)
		}
	}
	for query, want := range map[string]string{
		"active=maybe":      "must be true or false",
		"level=x":           "must be a whole number",
		"stock=-1":          "must be a whole number, zero or more",
		"weight=heavy":      "must be a number",
		"made_at=yesterday": "must be a time such as 2006-01-02T15:04:05Z",
	} {
		status, reply := a.do("GET", "/gadgets?"+query, "")
		fields, _ := reply["fields"].(map[string]any)
		field := strings.SplitN(query, "=", 2)[0]
		if status != http.StatusBadRequest || fields[field] != want {
			t.Errorf("%s: got %d %v", query, status, reply)
		}
	}
}

func TestTheDocumentDescribesEveryKindOfField(t *testing.T) {
	a := gadgets(t)
	_, doc := a.do("GET", "/openapi.json", "")
	schema := doc["components"].(map[string]any)["schemas"].(map[string]any)["Gadget"].(map[string]any)
	got, _ := json.Marshal(schema["properties"])
	var properties map[string]map[string]any
	_ = json.Unmarshal(got, &properties)
	for field, want := range map[string]string{
		"name": `{"type":"string"}`, "active": `{"type":"boolean"}`, "level": `{"type":"integer"}`,
		"stock": `{"type":"integer"}`, "weight": `{"type":"number"}`, "meta": `{"type":"object"}`,
		"made_at": `{"format":"date-time","nullable":true,"type":"string"}`,
		"tags":    `{"items":{"type":"string"},"type":"array"}`,
		"data":    `{"format":"byte","type":"string"}`,
		"id":      `{"readOnly":true,"type":"integer"}`,
	} {
		if got, _ := json.Marshal(properties[field]); string(got) != want {
			t.Errorf("%s is described as %s, want %s", field, got, want)
		}
	}

	// Describe tells code the same, in the admin's words.
	described := map[string]gorf.Field{}
	for _, f := range gorf.Describe[Gadget]() {
		described[f.Name] = f
	}
	for name, want := range map[string]gorf.Field{
		"name":    {Name: "name", Type: "string", Required: true},
		"id":      {Name: "id", Type: "integer", ReadOnly: true},
		"made_at": {Name: "made_at", Type: "datetime", Nullable: true},
		"tags":    {Name: "tags", Type: "array"},
		"meta":    {Name: "meta", Type: "object"},
		"weight":  {Name: "weight", Type: "number"},
		"active":  {Name: "active", Type: "boolean"},
	} {
		if described[name] != want {
			t.Errorf("%s is described as %+v, want %+v", name, described[name], want)
		}
	}
}

func TestAProjectSaysWhatItWasBuiltFrom(t *testing.T) {
	gin.SetMode(gin.TestMode)
	hidden := &gorf.BaseApp{Title: "hidden", Info: "Not in the document", RoutesFunc: func(r *gorf.Router) {
		r.Undocumented().GET("/hidden", gorf.Require(gorf.ActionList, gorf.AllowAny), func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"found": true})
		})
	}}
	// An address nothing can listen on, so Run returns at once.
	p, err := gorf.New(gorf.Settings{Title: "Shop", Addr: "256.256.256.256:1"}, hidden)
	if err != nil {
		t.Fatal(err)
	}
	if p.Settings().Title != "Shop" || len(p.Apps()) != 1 || p.Apps()[0].Name() != "hidden" || hidden.Description() != "Not in the document" {
		t.Errorf("settings %+v, apps %v", p.Settings(), p.Apps())
	}
	if p.Engine() == nil {
		t.Error("the project has no engine")
	}
	a := &api{t: t, p: p}
	if status, reply := a.do("GET", "/hidden", ""); status != http.StatusOK || reply["found"] != true {
		t.Errorf("AllowAny refused: %d %v", status, reply)
	}
	if err := p.Run(); err == nil {
		t.Error("Run on an impossible address returned no error")
	}
	if err := gorf.NotFound("no such thing"); err.Error() != "no such thing" {
		t.Errorf("an error reads %q", err.Error())
	}
}

// gorf:"text" marks a string that holds long text. It is still a string
// to a client, and a number tagged so is left as it is.
func TestLongTextIsMarked(t *testing.T) {
	type Article struct {
		Title string `json:"title"`
		Body  string `json:"body" gorf:"text"`
		Words int    `json:"words" gorf:"text"`
	}
	for _, f := range gorf.Describe[Article]() {
		if f.Text != (f.Name == "body") {
			t.Errorf("%s: Text is %v", f.Name, f.Text)
		}
	}
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "t.sqlite")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	type Essay struct {
		gormi.Model
		Body string `json:"body" gorf:"text"`
	}
	app := &gorf.BaseApp{Title: "essays", RoutesFunc: func(r *gorf.Router) {
		(&gorf.ViewSet[Essay]{Repo: gormi.MustRepository[Essay](db)}).Register(r, "/essays")
	}}
	p, err := gorf.New(gorf.Settings{}, app)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	p.ServeHTTP(w, httptest.NewRequest("GET", "/openapi.json", nil))
	if !strings.Contains(w.Body.String(), `"body":{"type":"string","x-gorf-text":true}`) {
		t.Errorf("the document does not mark the long text: %s", w.Body.String())
	}
}
