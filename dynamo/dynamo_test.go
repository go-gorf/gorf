package dynamo_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/gin-gonic/gin"
	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/dynamo"
)

type Book struct {
	dynamo.Model
	Title string  `json:"title" binding:"required"`
	ISBN  string  `json:"isbn" gorf:"unique"`
	Shelf *string `json:"shelf" gorf:"unique"`
	Pages int     `json:"pages"`
	Lent  bool    `json:"lent"`
}

// Ticket has a number for its id, as a model made for GORM has.
type Ticket struct {
	ID    uint   `json:"id" gorf:"readonly"`
	Title string `json:"title"`
}

// each runs the test against Memory and, where DYNAMODB_ENDPOINT says
// there is one (DynamoDB Local, in the pipeline), against DynamoDB.
func each(t *testing.T, test func(t *testing.T, client dynamo.Client, table string)) {
	t.Run("memory", func(t *testing.T) { test(t, dynamo.NewMemory(), "things") })
	endpoint := os.Getenv("DYNAMODB_ENDPOINT")
	if endpoint == "" {
		return
	}
	t.Run("dynamodb", func(t *testing.T) {
		ctx := context.Background()
		cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion("eu-north-1"),
			config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("local", "local", "")))
		if err != nil {
			t.Fatal(err)
		}
		client := dynamodb.NewFromConfig(cfg, func(o *dynamodb.Options) { o.BaseEndpoint = aws.String(endpoint) })
		table := fmt.Sprintf("test-%d", time.Now().UnixNano())
		// Twice: a table that is there is left alone.
		for range 2 {
			if err := dynamo.CreateTable(ctx, client, table); err != nil {
				t.Fatal(err)
			}
		}
		t.Cleanup(func() { _, _ = client.DeleteTable(ctx, &dynamodb.DeleteTableInput{TableName: &table}) })
		test(t, client, table)
	})
}

func fields(err error) map[string]string {
	var e *gorf.Error
	if errors.As(err, &e) {
		return e.Fields
	}
	return nil
}

func TestAnObjectIsCreatedReadChangedAndDeleted(t *testing.T) {
	each(t, func(t *testing.T, client dynamo.Client, table string) {
		ctx := context.Background()
		repo := dynamo.MustRepository[Book](client, table)
		shelf := "A1"
		book := &Book{Title: "Dune", ISBN: "1", Shelf: &shelf, Pages: 600}
		if err := repo.Create(ctx, book); err != nil {
			t.Fatal(err)
		}
		if len(book.ID) != 32 || book.CreatedAt.IsZero() || !book.CreatedAt.Equal(book.UpdatedAt) {
			t.Fatalf("the new book was not filled in: %+v", book)
		}
		got, err := repo.Get(ctx, book.ID)
		if err != nil || got.Title != "Dune" || *got.Shelf != "A1" || got.Pages != 600 || !got.CreatedAt.Equal(book.CreatedAt) {
			t.Fatalf("got %+v, %v", got, err)
		}

		// An update writes every field, also the ones now empty, and
		// keeps the id and the time of creation whatever is sent.
		time.Sleep(2 * time.Millisecond)
		changed := &Book{Model: dynamo.Model{ID: "other", CreatedAt: time.Unix(0, 0)}, Title: "Dune Messiah", ISBN: "1"}
		if err := repo.Update(ctx, book.ID, changed); err != nil {
			t.Fatal(err)
		}
		got, _ = repo.Get(ctx, book.ID)
		if got.Title != "Dune Messiah" || got.Shelf != nil || got.Pages != 0 || got.ID != book.ID ||
			!got.CreatedAt.Equal(book.CreatedAt) || !got.UpdatedAt.After(book.UpdatedAt) {
			t.Fatalf("after the update: %+v", got)
		}

		if err := repo.Delete(ctx, book.ID); err != nil {
			t.Fatal(err)
		}
		for name, err := range map[string]error{
			"get":    func() error { _, err := repo.Get(ctx, book.ID); return err }(),
			"update": repo.Update(ctx, book.ID, &Book{Title: "x"}),
			"delete": repo.Delete(ctx, book.ID),
		} {
			if !errors.Is(err, gorf.ErrNotFound) {
				t.Errorf("%s of a deleted book: %v", name, err)
			}
		}
		// The rows the repository keeps for itself are nobody's object.
		for _, id := range []string{"", "#next", "#unique#ISBN#1"} {
			if _, err := repo.Get(ctx, id); !errors.Is(err, gorf.ErrNotFound) {
				t.Errorf("get %q: %v", id, err)
			}
		}
	})
}

func TestAUniqueFieldIsHeldByOneObject(t *testing.T) {
	each(t, func(t *testing.T, client dynamo.Client, table string) {
		ctx := context.Background()
		repo := dynamo.MustRepository[Book](client, table)
		first := &Book{Title: "a", ISBN: "1"}
		second := &Book{Title: "b", ISBN: "2"}
		for _, b := range []*Book{first, second, {Title: "no isbn"}, {Title: "nor this"}} {
			if err := repo.Create(ctx, b); err != nil {
				t.Fatal(err)
			}
		}
		err := repo.Create(ctx, &Book{Title: "c", ISBN: "1"})
		if fields(err)["isbn"] != "is already taken" {
			t.Fatalf("a second book with the ISBN: %v", err)
		}
		if found, _ := repo.List(ctx, gorf.Query{}); len(found.Items) != 4 {
			t.Fatalf("the refused book left something behind: %d books", len(found.Items))
		}
		// Nor can a book take another's by a change, and a refused
		// change changes nothing.
		if err := repo.Update(ctx, second.ID, &Book{Title: "changed", ISBN: "1"}); fields(err)["isbn"] == "" {
			t.Fatalf("taking another book's ISBN: %v", err)
		}
		if got, _ := repo.Get(ctx, second.ID); got.Title != "b" {
			t.Errorf("the refused change was made: %+v", got)
		}
		// A value that is let go of, by a change or by deleting, is free.
		if err := repo.Update(ctx, first.ID, &Book{Title: "a", ISBN: "9"}); err != nil {
			t.Fatal(err)
		}
		if err := repo.Update(ctx, second.ID, &Book{Title: "b", ISBN: "1"}); err != nil {
			t.Fatalf("taking an ISBN that was let go of: %v", err)
		}
		if err := repo.Delete(ctx, first.ID); err != nil {
			t.Fatal(err)
		}
		if err := repo.Create(ctx, &Book{Title: "d", ISBN: "9"}); err != nil {
			t.Fatalf("taking a deleted book's ISBN: %v", err)
		}
		// An id that is given is used, once.
		if err := repo.Create(ctx, &Book{Model: dynamo.Model{ID: "mine"}, Title: "e"}); err != nil {
			t.Fatal(err)
		}
		if err := repo.Create(ctx, &Book{Model: dynamo.Model{ID: "mine"}, Title: "f"}); fields(err)["id"] == "" {
			t.Errorf("a second book with the id: %v", err)
		}
		if err := repo.Create(ctx, &Book{Model: dynamo.Model{ID: "#next"}, Title: "g"}); fields(err)["id"] == "" {
			t.Errorf("a book with one of the repository's own keys: %v", err)
		}
	})
}

func TestAListIsFilteredSearchedAndPagedByCursor(t *testing.T) {
	each(t, func(t *testing.T, client dynamo.Client, table string) {
		ctx := context.Background()
		repo := dynamo.MustRepository[Book](client, table)
		for i := range 25 {
			b := &Book{Title: fmt.Sprintf("Book %02d", i), ISBN: fmt.Sprint(i), Pages: 100 * (i % 2), Lent: i%5 == 0}
			if err := repo.Create(ctx, b); err != nil {
				t.Fatal(err)
			}
		}
		// Every book is on one page or another, once.
		seen := map[string]bool{}
		query, pages := gorf.Query{Limit: 4}, 0
		for {
			found, err := repo.List(ctx, query)
			if err != nil {
				t.Fatal(err)
			}
			if found.Total != -1 {
				t.Fatalf("a table is not counted: %d", found.Total)
			}
			for _, b := range found.Items {
				if seen[b.Title] {
					t.Fatalf("%s is on two pages", b.Title)
				}
				seen[b.Title] = true
			}
			pages++
			if found.Next == "" {
				break
			}
			if len(found.Items) != 4 {
				t.Fatalf("a page before the last has %d books", len(found.Items))
			}
			query.After = found.Next
		}
		if len(seen) != 25 || pages != 7 {
			t.Fatalf("%d books on %d pages, want 25 on 7", len(seen), pages)
		}

		count := func(q gorf.Query) int {
			t.Helper()
			found, err := repo.List(ctx, q)
			if err != nil {
				t.Fatal(err)
			}
			return len(found.Items)
		}
		if n := count(gorf.Query{Filters: []gorf.Filter{{Field: "Lent", Value: true}}}); n != 5 {
			t.Errorf("%d lent books, want 5", n)
		}
		if n := count(gorf.Query{Filters: []gorf.Filter{{Field: "Lent", Value: true}, {Field: "Pages", Value: 100}}}); n != 2 {
			t.Errorf("%d lent books of 100 pages, want 2", n)
		}
		if n := count(gorf.Query{Search: "bOOk 1", SearchFields: []string{"ISBN", "Title"}}); n != 10 {
			t.Errorf("%d books found, want 10", n)
		}
		// A filter that few pass still fills its pages.
		found, err := repo.List(ctx, gorf.Query{Limit: 3, Filters: []gorf.Filter{{Field: "Lent", Value: true}}})
		if err != nil || len(found.Items) != 3 || found.Next == "" {
			t.Fatalf("the first page of lent books: %d, next %q, %v", len(found.Items), found.Next, err)
		}
		rest, _ := repo.List(ctx, gorf.Query{Limit: 3, After: found.Next, Filters: []gorf.Filter{{Field: "Lent", Value: true}}})
		if len(rest.Items) != 2 || rest.Next != "" {
			t.Errorf("the last page of lent books: %d, next %q", len(rest.Items), rest.Next)
		}

		for name, q := range map[string]gorf.Query{
			"a sort":              {Order: []gorf.Order{{Field: "Title"}}},
			"an unknown filter":   {Filters: []gorf.Filter{{Field: "Colour", Value: 1}}},
			"an unknown search":   {Search: "x", SearchFields: []string{"Colour"}},
			"a cursor that is no": {After: "!!"},
		} {
			if _, err := repo.List(ctx, q); err == nil {
				t.Errorf("%s was accepted", name)
			}
		}
	})
}

func TestAnIDThatIsANumberIsCountedUp(t *testing.T) {
	each(t, func(t *testing.T, client dynamo.Client, table string) {
		ctx := context.Background()
		repo := dynamo.MustRepository[Ticket](client, table)
		for want := uint(1); want <= 3; want++ {
			ticket := &Ticket{Title: "t"}
			if err := repo.Create(ctx, ticket); err != nil || ticket.ID != want {
				t.Fatalf("ticket %d got the id %d, %v", want, ticket.ID, err)
			}
		}
		if got, err := repo.Get(ctx, "2"); err != nil || got.ID != 2 {
			t.Fatalf("got %+v, %v", got, err)
		}
		for _, id := range []string{"two", "0", "-1", "99"} {
			if _, err := repo.Get(ctx, id); !errors.Is(err, gorf.ErrNotFound) {
				t.Errorf("get %q: %v", id, err)
			}
			if err := repo.Update(ctx, id, &Ticket{}); !errors.Is(err, gorf.ErrNotFound) {
				t.Errorf("update %q: %v", id, err)
			}
		}
		if found, _ := repo.List(ctx, gorf.Query{}); len(found.Items) != 3 {
			t.Errorf("the counter is listed as a ticket: %d", len(found.Items))
		}
	})
}

func TestAModelThatCannotBeStoredIsRefused(t *testing.T) {
	type NoID struct{ Title string }
	type OddID struct{ ID float64 }
	if _, err := dynamo.NewRepository[NoID](dynamo.NewMemory(), "t"); err == nil {
		t.Error("a model with no ID was accepted")
	}
	if _, err := dynamo.NewRepository[OddID](dynamo.NewMemory(), "t"); err == nil {
		t.Error("a model whose ID is a fraction was accepted")
	}
	if _, err := dynamo.NewRepository[string](dynamo.NewMemory(), "t"); err == nil {
		t.Error("a model that is no struct was accepted")
	}
	defer func() {
		if recover() == nil {
			t.Error("MustRepository did not panic")
		}
	}()
	dynamo.MustRepository[NoID](dynamo.NewMemory(), "t")
}

// A ViewSet over a table pages by cursor, leaves the count out, and
// refuses at the start what the store cannot do.
func TestAViewSetOverATable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := dynamo.MustRepository[Book](dynamo.NewMemory(), "books")
	for i := range 3 {
		if err := repo.Create(context.Background(), &Book{Title: fmt.Sprintf("Book %d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	app := &gorf.BaseApp{Title: "books", RoutesFunc: func(r *gorf.Router) {
		(&gorf.ViewSet[Book]{Repo: repo, PageSize: 2, SearchFields: []string{"title"}, FilterFields: []string{"lent"}}).Register(r, "/books")
	}}
	p, err := gorf.New(gorf.Settings{}, app)
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string) string {
		w := httptest.NewRecorder()
		p.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s: %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	first := get("/books?lent=false")
	if strings.Contains(first, `"count"`) || strings.Count(first, `"title"`) != 2 || !strings.Contains(first, `"next":"/books?cursor=`) {
		t.Fatalf("the first page: %s", first)
	}
	var page struct{ Next string }
	if err := json.Unmarshal([]byte(first), &page); err != nil {
		t.Fatal(err)
	}
	next := page.Next
	if !strings.Contains(next, "lent=false") {
		t.Errorf("the next page forgets the filter: %s", next)
	}
	last := get(next)
	if strings.Count(last, `"title"`) != 1 || !strings.Contains(last, `"next":null`) {
		t.Fatalf("the last page: %s", last)
	}
	if doc := get("/openapi.json"); !strings.Contains(doc, `"name":"cursor"`) || strings.Contains(doc, `"name":"page"`) {
		t.Error("the document does not describe paging by cursor")
	}
	w := httptest.NewRecorder()
	p.ServeHTTP(w, httptest.NewRequest("GET", "/books?cursor=!!", nil))
	if w.Code != http.StatusBadRequest {
		t.Errorf("a cursor that is none: %d", w.Code)
	}

	// What the store cannot do stops the program at its start, as a
	// misnamed field does.
	defer func() {
		if problem := fmt.Sprint(recover()); !strings.Contains(problem, "cannot sort") {
			t.Errorf("a ViewSet that sorts a table: %s", problem)
		}
	}()
	sorted := &gorf.BaseApp{Title: "sorted", RoutesFunc: func(r *gorf.Router) {
		(&gorf.ViewSet[Book]{Repo: repo, Ordering: []string{"title"}}).Register(r, "/sorted")
	}}
	_, _ = gorf.New(gorf.Settings{}, sorted)
}
