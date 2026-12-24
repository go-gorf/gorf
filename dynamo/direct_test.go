package dynamo_test

import (
	"context"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/go-gorf/gorf/dynamo"
)

func TestTheSDKIsThereForWhatTheRepositoryDoesNotDo(t *testing.T) {
	each(t, func(t *testing.T, client dynamo.Client, table string) {
		ctx := context.Background()
		books := dynamo.MustRepository[Book](client, table)
		if books.Client() != client || books.Table() != table {
			t.Fatal("the repository does not give back its client and table")
		}
		// A unique field and a first id leave rows of the repository's own.
		kept := &Book{Title: "Go", ISBN: "1"}
		if err := books.Create(ctx, kept); err != nil {
			t.Fatal(err)
		}

		// A write of one's own, of an item the repository shaped...
		mine := &Book{Model: dynamo.Model{ID: "mine"}, Title: "By hand", Pages: 7}
		item, err := books.Item(mine)
		if err != nil {
			t.Fatal(err)
		}
		_, err = books.Client().TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
			TransactItems: []types.TransactWriteItem{{Put: &types.Put{TableName: &table, Item: item}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		// ...is an object like any other to the repository.
		if got, err := books.Get(ctx, "mine"); err != nil || got.Pages != 7 {
			t.Fatalf("got %+v, %v", got, err)
		}

		// A read of one's own, by the repository's key.
		out, err := books.Client().GetItem(ctx, &dynamodb.GetItemInput{TableName: &table, Key: books.Key(kept.ID)})
		if err != nil || len(out.Item) == 0 {
			t.Fatalf("got %v, %v", out, err)
		}

		// Items of a scan of one's own become objects; the repository's
		// own rows are not among them.
		scan, err := books.Client().Scan(ctx, &dynamodb.ScanInput{TableName: &table})
		if err != nil {
			t.Fatal(err)
		}
		objects, err := books.Objects(scan.Items)
		if err != nil || len(objects) != 2 || len(scan.Items) <= 2 {
			t.Fatalf("%d objects of %d items, %v", len(objects), len(scan.Items), err)
		}
	})
}
