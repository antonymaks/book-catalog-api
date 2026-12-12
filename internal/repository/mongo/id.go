package mongo

import (
	"context"
	"errors"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// InitializeCounters adopts existing numeric IDs before the server starts accepting writes.
// $max keeps a reserved ID even when its document has since been deleted.
func InitializeCounters(ctx context.Context, db *mongo.Database) error {
	for _, name := range []string{"authors", "books", "users", "publishers", "reviews"} {
		highest, err := highestID(ctx, db.Collection(name), "id")
		if err != nil {
			return err
		}
		// Old catalogs can contain reading-list references to deleted books.
		if name == "books" {
			referenced, err := highestID(ctx, db.Collection("reading_list"), "book_id")
			if err != nil {
				return err
			}
			highest = max(highest, referenced)
		}
		_, err = db.Collection("counters").UpdateOne(ctx, bson.M{"_id": name},
			bson.M{"$max": bson.M{"value": highest}}, options.UpdateOne().SetUpsert(true))
		if err != nil {
			return fmt.Errorf("initialize %s counter: %w", name, err)
		}
	}
	return nil
}

func highestID(ctx context.Context, collection *mongo.Collection, field string) (int64, error) {
	var result map[string]int64
	err := collection.FindOne(ctx, bson.D{}, options.FindOne().
		SetProjection(bson.M{"_id": 0, field: 1}).SetSort(bson.D{{Key: field, Value: -1}})).Decode(&result)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return 0, nil
	}
	return result[field], err
}

func nextID(ctx context.Context, db *mongo.Database, name string) (int64, error) {
	var counter struct{ Value int64 }
	err := db.Collection("counters").FindOneAndUpdate(ctx, bson.M{"_id": name},
		bson.M{"$inc": bson.M{"value": int64(1)}},
		options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&counter)
	if err != nil {
		return 0, fmt.Errorf("allocate %s id: %w", name, err)
	}
	return counter.Value, nil
}
