package main

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/glebarez/sqlite"
	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/auth/local"
	"github.com/go-gorf/gorf/dynamo"
	"github.com/go-gorf/gorf/examples/todo/lists"
	"github.com/go-gorf/gorf/examples/todo/todos"
	"github.com/go-gorf/gorf/gormi"
	"gorm.io/gorm"
)

// stores are where the project keeps everything. The apps are given
// repositories and never learn which store is behind them, which is what
// lets the same project run on SQLite and on DynamoDB.
type stores struct {
	Todos gorf.Repository[todos.Todo]
	Lists gorf.Repository[lists.List]
	Users local.Stores
}

// sqlStores keeps everything in a SQLite file, through GORM, and makes
// or updates its tables.
func sqlStores(file string) (stores, error) {
	db, err := gorm.Open(sqlite.Open(file), &gorm.Config{})
	if err != nil {
		return stores{}, err
	}
	return gormStores(db)
}

func gormStores(db *gorm.DB) (stores, error) {
	if err := db.AutoMigrate(&todos.Todo{}, &lists.List{}, &local.User{}, &local.Group{}); err != nil {
		return stores{}, err
	}
	return stores{
		Todos: gormi.MustRepository[todos.Todo](db),
		Lists: gormi.MustRepository[lists.List](db),
		Users: local.Stores{
			Users:  gormi.MustRepository[local.User](db),
			Groups: gormi.MustRepository[local.Group](db),
		},
	}, nil
}

// The tables the project needs in DynamoDB, each with one key: a string
// named "pk".
var tables = []string{"todo-todos", "todo-lists", "todo-users", "todo-groups"}

// dynamoStores keeps everything in DynamoDB tables. The models are the
// same ones: their ids are numbers, which the tables count up.
func dynamoStores(client dynamo.Client) stores {
	return stores{
		Todos: dynamo.MustRepository[todos.Todo](client, tables[0]),
		Lists: dynamo.MustRepository[lists.List](client, tables[1]),
		Users: local.Stores{
			Users:  dynamo.MustRepository[local.User](client, tables[2]),
			Groups: dynamo.MustRepository[local.Group](client, tables[3]),
		},
	}
}

// dynamoClient returns the client for DynamoDB. Given the endpoint of
// DynamoDB Local it makes the tables there; without one it is the AWS
// account of the environment, where the tables are made with the rest of
// the infrastructure.
func dynamoClient(ctx context.Context, endpoint string) (*dynamodb.Client, error) {
	if endpoint == "" {
		cfg, err := awsconfig.LoadDefaultConfig(ctx)
		if err != nil {
			return nil, err
		}
		return dynamodb.NewFromConfig(cfg), nil
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion("local"),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("local", "local", "")))
	if err != nil {
		return nil, err
	}
	client := dynamodb.NewFromConfig(cfg, func(o *dynamodb.Options) { o.BaseEndpoint = aws.String(endpoint) })
	for _, table := range tables {
		if err := dynamo.CreateTable(ctx, client, table); err != nil {
			return nil, err
		}
	}
	return client, nil
}
