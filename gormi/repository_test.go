package gormi

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/go-gorf/gorf"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type book struct {
	Model
	Title string `json:"title"`
	Pages int    `json:"pages"`
}

type tag struct {
	Slug string `gorm:"primaryKey"`
	Name string
}

type keyless struct {
	Name string
}

func open(t *testing.T, models ...any) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.sqlite")),
		&gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(models...); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestRepository(t *testing.T) {
	ctx := context.Background()
	repo, err := NewRepository[book](open(t, &book{}))
	if err != nil {
		t.Fatal(err)
	}

	b := &book{Title: "Go", Pages: 300}
	if err := repo.Create(ctx, b); err != nil || b.ID != 1 {
		t.Fatalf("create: id %d, %v", b.ID, err)
	}
	created := b.CreatedAt

	// An update writes empty values too, and keeps the key and created_at
	// whatever the object passed in says.
	change := &book{Model: Model{ID: 42}, Title: "Go, 2nd edition"}
	if err := repo.Update(ctx, "1", change); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(ctx, "1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Go, 2nd edition" || got.Pages != 0 || got.ID != 1 || !got.CreatedAt.Equal(created) {
		t.Fatalf("after update: %+v", got)
	}
	if change.ID != 1 {
		t.Fatalf("update left the object with id %d", change.ID)
	}

	if err := repo.Update(ctx, "9", &book{Title: "x"}); !errors.Is(err, gorf.ErrNotFound) {
		t.Fatalf("updating what is not there: %v", err)
	}
	if _, err := repo.Get(ctx, "abc"); !errors.Is(err, gorf.ErrNotFound) {
		t.Fatalf("an id that is no number: %v", err)
	}
	if err := repo.Delete(ctx, "1"); err != nil {
		t.Fatal(err)
	}
	if err := repo.Delete(ctx, "1"); !errors.Is(err, gorf.ErrNotFound) {
		t.Fatalf("deleting twice: %v", err)
	}
}

func TestListCountsBeforePaging(t *testing.T) {
	ctx := context.Background()
	repo := MustRepository[book](open(t, &book{}))
	for _, title := range []string{"a", "b", "c"} {
		if err := repo.Create(ctx, &book{Title: title, Pages: 10}); err != nil {
			t.Fatal(err)
		}
	}
	found, err := repo.List(ctx, gorf.Query{
		Limit: 2, Offset: 1,
		Filters: []gorf.Filter{{Field: "Pages", Value: 10}},
		Order:   []gorf.Order{{Field: "Title", Desc: true}},
	})
	items, total := found.Items, found.Total
	if err != nil || total != 3 || len(items) != 2 || items[0].Title != "b" || items[1].Title != "a" {
		t.Fatalf("got %d of %d: %+v, %v", len(items), total, items, err)
	}
	if _, err := repo.List(ctx, gorf.Query{Filters: []gorf.Filter{{Field: "Colour", Value: 1}}}); err == nil {
		t.Fatal("a filter on a field the model does not have was accepted")
	}
}

func TestStringKeys(t *testing.T) {
	ctx := context.Background()
	repo := MustRepository[tag](open(t, &tag{}))
	if err := repo.Create(ctx, &tag{Slug: "go", Name: "Go"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.Update(ctx, "go", &tag{Slug: "rust", Name: "Golang"}); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(ctx, "go")
	if err != nil || got.Name != "Golang" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestModelNeedsAKey(t *testing.T) {
	if _, err := NewRepository[keyless](open(t)); err == nil {
		t.Fatal("a model with no primary key was accepted")
	}
}

func TestIDsThatCannotBeKeysAreNotFound(t *testing.T) {
	ctx := context.Background()
	repo := MustRepository[book](open(t, &book{}))
	if err := repo.Create(ctx, &book{Title: "Go"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"abc", "-1", "1.5", "", "99"} {
		if _, err := repo.Get(ctx, id); !errors.Is(err, gorf.ErrNotFound) {
			t.Errorf("Get(%q): %v", id, err)
		}
		if err := repo.Update(ctx, id, &book{Title: "x"}); !errors.Is(err, gorf.ErrNotFound) {
			t.Errorf("Update(%q): %v", id, err)
		}
		if err := repo.Delete(ctx, id); !errors.Is(err, gorf.ErrNotFound) {
			t.Errorf("Delete(%q): %v", id, err)
		}
	}
	if found, _ := repo.List(ctx, gorf.Query{}); found.Total != 1 {
		t.Errorf("%d books are left, want the one", found.Total)
	}
}

// signed has a key that may be negative.
type signed struct {
	ID   int `gorm:"primaryKey"`
	Name string
}

func TestSignedKeys(t *testing.T) {
	ctx := context.Background()
	repo := MustRepository[signed](open(t, &signed{}))
	if err := repo.Create(ctx, &signed{ID: -3, Name: "below zero"}); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.Get(ctx, "-3"); err != nil || got.Name != "below zero" {
		t.Errorf("got %+v, %v", got, err)
	}
	if _, err := repo.Get(ctx, "three"); !errors.Is(err, gorf.ErrNotFound) {
		t.Errorf("a word as a key: %v", err)
	}
}

func TestListRefusesFieldsTheModelLacks(t *testing.T) {
	ctx := context.Background()
	repo := MustRepository[book](open(t, &book{}))
	for name, q := range map[string]gorf.Query{
		"a filter": {Filters: []gorf.Filter{{Field: "Missing", Value: 1}}},
		"a search": {Search: "go", SearchFields: []string{"Missing"}},
		"an order": {Order: []gorf.Order{{Field: "Missing"}}},
	} {
		if _, err := repo.List(ctx, q); err == nil {
			t.Errorf("%s on a field the model lacks was accepted", name)
		}
	}
}

func TestSearchTakesItsWordsLiterally(t *testing.T) {
	ctx := context.Background()
	repo := MustRepository[book](open(t, &book{}))
	for _, title := range []string{"100% Go", "Go_lang", "Golang"} {
		if err := repo.Create(ctx, &book{Title: title}); err != nil {
			t.Fatal(err)
		}
	}
	for search, want := range map[string]int64{"%": 1, "_": 1, "go": 3, "nothing": 0} {
		found, err := repo.List(ctx, gorf.Query{Search: search, SearchFields: []string{"Title"}})
		total := found.Total
		if err != nil || total != want {
			t.Errorf("searching %q: %d found, %v; want %d", search, total, err, want)
		}
	}
}

func TestAStoreThatFailsSaysSo(t *testing.T) {
	ctx := context.Background()
	// The table was never made, so every statement fails.
	repo := MustRepository[book](open(t))
	if _, err := repo.List(ctx, gorf.Query{}); err == nil {
		t.Error("List on a missing table returned no error")
	}
	if err := repo.Delete(ctx, "1"); err == nil || errors.Is(err, gorf.ErrNotFound) {
		t.Errorf("Delete on a missing table: %v", err)
	}
	if _, err := repo.Get(ctx, "1"); err == nil || errors.Is(err, gorf.ErrNotFound) {
		t.Errorf("Get on a missing table: %v", err)
	}
}

func TestMustRepositoryPanicsOnAModelWithNoKey(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("a model with no primary key was accepted")
		}
	}()
	MustRepository[keyless](open(t))
}
