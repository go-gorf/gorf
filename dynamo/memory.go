package dynamo

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// Memory is a Client that keeps its tables in memory, for tests: a
// project's tests can run its repositories with no DynamoDB to reach. It
// does what a Repository asks of DynamoDB and nothing more, and any table
// that is named exists.
type Memory struct {
	mu     sync.Mutex
	tables map[string]map[string]map[string]types.AttributeValue
}

// NewMemory returns an empty Memory.
func NewMemory() *Memory {
	return &Memory{tables: map[string]map[string]map[string]types.AttributeValue{}}
}

var _ Client = (*Memory)(nil)

func (m *Memory) table(name *string) map[string]map[string]types.AttributeValue {
	t, ok := m.tables[aws.ToString(name)]
	if !ok {
		t = map[string]map[string]types.AttributeValue{}
		m.tables[aws.ToString(name)] = t
	}
	return t
}

func pkOf(key map[string]types.AttributeValue) (string, error) {
	pk, ok := key[keyName].(*types.AttributeValueMemberS)
	if !ok {
		return "", errors.New("dynamo: the key is one string named pk")
	}
	return pk.Value, nil
}

func copied(item map[string]types.AttributeValue) map[string]types.AttributeValue {
	out := make(map[string]types.AttributeValue, len(item))
	for name, value := range item {
		out[name] = value
	}
	return out
}

// GetItem implements Client.
func (m *Memory) GetItem(_ context.Context, in *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	pk, err := pkOf(in.Key)
	if err != nil {
		return nil, err
	}
	out := &dynamodb.GetItemOutput{}
	if item, ok := m.table(in.TableName)[pk]; ok {
		out.Item = copied(item)
	}
	return out, nil
}

// Scan implements Client. Rows come in the order of their keys.
func (m *Memory) Scan(_ context.Context, in *dynamodb.ScanInput, _ ...func(*dynamodb.Options)) (*dynamodb.ScanOutput, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	table := m.table(in.TableName)
	keys := make([]string, 0, len(table))
	for pk := range table {
		keys = append(keys, pk)
	}
	sort.Strings(keys)
	if in.ExclusiveStartKey != nil {
		after, err := pkOf(in.ExclusiveStartKey)
		if err != nil {
			return nil, err
		}
		keys = keys[sort.Search(len(keys), func(i int) bool { return keys[i] > after }):]
	}
	out := &dynamodb.ScanOutput{}
	for _, pk := range keys {
		out.Items = append(out.Items, copied(table[pk]))
		// As DynamoDB does, a scan that stops at its limit says where
		// it stopped, even when that was the table's last row.
		if in.Limit != nil && len(out.Items) == int(*in.Limit) {
			out.LastEvaluatedKey = keyOf(pk)
			break
		}
	}
	out.Count = int32(len(out.Items))
	return out, nil
}

// UpdateItem implements Client, for the one update a Repository makes:
// counting up a table's next id.
func (m *Memory) UpdateItem(_ context.Context, in *dynamodb.UpdateItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if aws.ToString(in.UpdateExpression) != countUpExpr {
		return nil, errors.New("dynamo: Memory only counts up")
	}
	pk, err := pkOf(in.Key)
	if err != nil {
		return nil, err
	}
	table := m.table(in.TableName)
	item, ok := table[pk]
	if !ok {
		item = copied(in.Key)
		table[pk] = item
	}
	n := 0
	if was, ok := item[counterAttr].(*types.AttributeValueMemberN); ok {
		n, _ = strconv.Atoi(was.Value)
	}
	next := &types.AttributeValueMemberN{Value: strconv.Itoa(n + 1)}
	item[counterAttr] = next
	return &dynamodb.UpdateItemOutput{Attributes: map[string]types.AttributeValue{counterAttr: next}}, nil
}

// TransactWriteItems implements Client: every write, or none of them.
func (m *Memory) TransactWriteItems(_ context.Context, in *dynamodb.TransactWriteItemsInput, _ ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	type write struct {
		table map[string]map[string]types.AttributeValue
		pk    string
		item  map[string]types.AttributeValue // nil deletes
	}
	writes := make([]write, len(in.TransactItems))
	reasons := make([]types.CancellationReason, len(in.TransactItems))
	refused := false
	for i, w := range in.TransactItems {
		var (
			name      *string
			key       map[string]types.AttributeValue
			condition *string
			item      map[string]types.AttributeValue
		)
		switch {
		case w.Put != nil:
			name, key, condition, item = w.Put.TableName, w.Put.Item, w.Put.ConditionExpression, copied(w.Put.Item)
		case w.Delete != nil:
			name, key, condition = w.Delete.TableName, w.Delete.Key, w.Delete.ConditionExpression
		default:
			return nil, errors.New("dynamo: Memory only puts and deletes")
		}
		pk, err := pkOf(key)
		if err != nil {
			return nil, err
		}
		table := m.table(name)
		_, present := table[pk]
		reasons[i] = types.CancellationReason{Code: aws.String("None")}
		switch aws.ToString(condition) {
		case "":
		case ifAbsent:
			if present {
				reasons[i].Code, refused = aws.String("ConditionalCheckFailed"), true
			}
		case ifPresent:
			if !present {
				reasons[i].Code, refused = aws.String("ConditionalCheckFailed"), true
			}
		default:
			return nil, errors.New("dynamo: Memory does not know the condition " + *condition)
		}
		writes[i] = write{table, pk, item}
	}
	if refused {
		return nil, &types.TransactionCanceledException{
			Message:             aws.String("Transaction cancelled, please refer cancellation reasons for specific reasons"),
			CancellationReasons: reasons,
		}
	}
	for _, w := range writes {
		if w.item == nil {
			delete(w.table, w.pk)
		} else {
			w.table[w.pk] = w.item
		}
	}
	return &dynamodb.TransactWriteItemsOutput{}, nil
}
