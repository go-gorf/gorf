package gormi

import (
	"context"
	"errors"
	"testing"

	"github.com/go-gorf/gorf"
	"gorm.io/gorm"
)

type author struct {
	Model
	Name  string  `json:"name"`
	Works []novel `json:"works" gorm:"foreignKey:AuthorID"`
}

type novel struct {
	Model
	Title    string `json:"title"`
	AuthorID uint   `json:"author_id"`
	Out      bool   `json:"out"`
}

// shelf has two authors: one with two novels, one of them out, and one
// with a single novel.
func shelf(t *testing.T) (*Repository[author], *Repository[novel]) {
	t.Helper()
	ctx := context.Background()
	db := open(t, &author{}, &novel{})
	authors, novels := MustRepository[author](db), MustRepository[novel](db)
	for _, a := range []author{
		{Name: "Woolf", Works: []novel{{Title: "Orlando"}, {Title: "The Waves", Out: true}}},
		{Name: "Eliot", Works: []novel{{Title: "Middlemarch"}}},
	} {
		if err := authors.Create(ctx, &a); err != nil {
			t.Fatal(err)
		}
	}
	return authors, novels
}

func TestTheDatabaseIsThereForWhatTheRepositoryDoesNotDo(t *testing.T) {
	ctx := context.Background()
	_, novels := shelf(t)

	// A query of one's own, starting from the model.
	var titles []string
	err := novels.DB(ctx).Joins("JOIN authors ON authors.id = novels.author_id").
		Where("authors.name = ?", "Woolf").Order("novels.title").Pluck("novels.title", &titles).Error
	if err != nil || len(titles) != 2 || titles[0] != "Orlando" {
		t.Fatalf("got %v, %v", titles, err)
	}

	// A transaction of one's own: what fails is undone.
	failed := errors.New("no")
	err = novels.DB(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&novel{Title: "Lost"}).Error; err != nil {
			return err
		}
		return failed
	})
	found, _ := novels.List(ctx, gorf.Query{})
	if !errors.Is(err, failed) || found.Total != 3 {
		t.Fatalf("after a failed transaction: %d novels, %v", found.Total, err)
	}
}

func TestScopesShapeWhatARepositoryReadsAndPicks(t *testing.T) {
	ctx := context.Background()
	_, novels := shelf(t)
	in := novels.With(func(db *gorm.DB) *gorm.DB { return db.Where("out = ?", false) })

	found, err := in.List(ctx, gorf.Query{Order: []gorf.Order{{Field: "Title"}}})
	if err != nil || found.Total != 2 || found.Items[0].Title != "Middlemarch" {
		t.Fatalf("got %+v, %v", found, err)
	}
	// The novel that is out is not there to get, change or delete.
	if _, err := in.Get(ctx, "2"); !errors.Is(err, gorf.ErrNotFound) {
		t.Fatalf("get: %v", err)
	}
	if err := in.Update(ctx, "2", &novel{Title: "Taken"}); !errors.Is(err, gorf.ErrNotFound) {
		t.Fatalf("update: %v", err)
	}
	if err := in.Delete(ctx, "2"); !errors.Is(err, gorf.ErrNotFound) {
		t.Fatalf("delete: %v", err)
	}
	if err := in.Update(ctx, "1", &novel{Title: "Orlando: A Biography", AuthorID: 1}); err != nil {
		t.Fatal(err)
	}
	// The repository it was made from still sees everything.
	if got, err := novels.Get(ctx, "2"); err != nil || got.Title != "The Waves" {
		t.Fatalf("the plain repository: %+v, %v", got, err)
	}
	// DB carries the scopes too.
	var n int64
	if err := in.DB(ctx).Count(&n).Error; err != nil || n != 2 {
		t.Fatalf("counted %d, %v", n, err)
	}
}

func TestScopesJoinAndPreload(t *testing.T) {
	ctx := context.Background()
	authors, novels := shelf(t)

	// A join: filters, search and order are still on the model's own
	// columns, though both tables have an id and a created_at.
	byWoolf := novels.With(func(db *gorm.DB) *gorm.DB {
		return db.Joins("JOIN authors ON authors.id = novels.author_id").Where("authors.name = ?", "Woolf")
	})
	found, err := byWoolf.List(ctx, gorf.Query{
		Filters: []gorf.Filter{{Field: "Out", Value: false}},
		Search:  "orl", SearchFields: []string{"Title"},
		Order: []gorf.Order{{Field: "ID", Desc: true}},
	})
	if err != nil || found.Total != 1 || found.Items[0].Title != "Orlando" {
		t.Fatalf("got %+v, %v", found, err)
	}
	if got, err := byWoolf.Get(ctx, "1"); err != nil || got.Title != "Orlando" {
		t.Fatalf("get through a join: %+v, %v", got, err)
	}
	if _, err := byWoolf.Get(ctx, "3"); !errors.Is(err, gorf.ErrNotFound) {
		t.Fatalf("another author's novel: %v", err)
	}

	// A preload: related objects come with each one.
	full := authors.With(func(db *gorm.DB) *gorm.DB { return db.Preload("Works") })
	got, err := full.Get(ctx, "1")
	if err != nil || len(got.Works) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	all, err := full.List(ctx, gorf.Query{})
	if err != nil || len(all.Items) != 2 || len(all.Items[1].Works) != 1 {
		t.Fatalf("list: %+v, %v", all, err)
	}
}
