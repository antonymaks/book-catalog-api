package mongo

import (
	"context"
	"reflect"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/event"
	driver "go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/x/mongo/driver/drivertest"
)

func TestCounterCommandsForExistingCatalog(t *testing.T) {
	cursor := func(collection string, batch ...bson.M) bson.D {
		if batch == nil {
			batch = []bson.M{}
		}
		return bson.D{{Key: "ok", Value: 1}, {Key: "cursor", Value: bson.M{
			"id": int64(0), "ns": "catalog." + collection, "firstBatch": batch,
		}}}
	}
	ok := bson.D{{Key: "ok", Value: 1}, {Key: "n", Value: 1}}
	mock := drivertest.NewMockDeployment(
		cursor("authors"), ok,
		cursor("books", bson.M{"id": 100}), cursor("reading_list", bson.M{"book_id": 150}), ok,
		cursor("users", bson.M{"id": 3}), ok,
		cursor("publishers", bson.M{"id": 7}), ok,
		cursor("reviews", bson.M{"id": 5}), ok,
		bson.D{{Key: "ok", Value: 1}, {Key: "value", Value: bson.M{"value": int64(151)}}},
	)
	floors := map[string]int64{}
	var allocation bson.Raw
	opts := options.Client().SetMonitor(&event.CommandMonitor{
		Started: func(ctx context.Context, e *event.CommandStartedEvent) {
			switch e.CommandName {
			case "update":
				update := e.Command.Lookup("updates").Array().Index(0).Document()
				if !update.Lookup("upsert").Boolean() {
					t.Error("missing counter upsert")
				}
				name := update.Lookup("q", "_id").StringValue()
				floors[name] = update.Lookup("u", "$max", "value").AsInt64()
			case "findAndModify":
				allocation = append(bson.Raw(nil), e.Command...)
			}
		},
	})
	opts.Deployment = mock
	client, err := driver.Connect(opts)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	defer client.Disconnect(ctx)
	db := client.Database("catalog")
	if err := InitializeCounters(ctx, db); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(floors, map[string]int64{"authors": 0, "books": 150, "users": 3, "publishers": 7, "reviews": 5}) {
		t.Fatal(floors)
	}
	id, err := nextID(ctx, db, "books")
	if err != nil || id != 151 {
		t.Fatalf("id=%d err=%v", id, err)
	}
	if allocation.Lookup("findAndModify").StringValue() != "counters" ||
		allocation.Lookup("query", "_id").StringValue() != "books" ||
		allocation.Lookup("update", "$inc", "value").AsInt64() != 1 ||
		!allocation.Lookup("new").Boolean() {
		t.Fatalf("unexpected allocation: %s", allocation)
	}
}
