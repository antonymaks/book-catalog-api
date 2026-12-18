package mongo

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"book-catalog-api/internal/apperror"
	"book-catalog-api/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type PublisherRepository struct {
	db *mongo.Database
}

func NewPublisherRepository(db *mongo.Database) *PublisherRepository {
	return &PublisherRepository{db: db}
}

// Compose runs one writer application per Mongo database. Share the guard across
// repository handles so deletion cannot race a checked assignment in that process.
var publisherLinks sync.RWMutex

func (r *PublisherRepository) GetAll(ctx context.Context) ([]domain.Publisher, error) {
	cursor, err := r.db.Collection("publishers").Find(ctx, bson.D{}, options.Find().SetSort(bson.D{{Key: "id", Value: 1}}))
	if err != nil {
		return nil, err
	}
	publishers := []domain.Publisher{}
	if err := cursor.All(ctx, &publishers); err != nil {
		return nil, err
	}
	return publishers, nil
}

func (r *PublisherRepository) GetByID(ctx context.Context, id int64) (*domain.Publisher, error) {
	var publisher domain.Publisher
	err := r.db.Collection("publishers").FindOne(ctx, bson.M{"id": id}).Decode(&publisher)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, apperror.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &publisher, nil
}

func (r *PublisherRepository) Create(ctx context.Context, name string) (*domain.Publisher, error) {
	if strings.TrimSpace(name) == "" {
		return nil, apperror.ErrEmptyPublisherName
	}
	id, err := nextID(ctx, r.db, "publishers")
	if err != nil {
		return nil, err
	}
	publisher := domain.Publisher{ID: id, Name: name}
	if _, err := r.db.Collection("publishers").InsertOne(ctx, publisher); err != nil {
		return nil, err
	}
	return &publisher, nil
}

func (r *PublisherRepository) Update(ctx context.Context, id int64, name string) (*domain.Publisher, error) {
	if strings.TrimSpace(name) == "" {
		return nil, apperror.ErrEmptyPublisherName
	}
	result, err := r.db.Collection("publishers").UpdateOne(ctx, bson.M{"id": id}, bson.M{"$set": bson.M{"name": name}})
	if err != nil {
		return nil, err
	}
	if result.MatchedCount == 0 {
		return nil, apperror.ErrNotFound
	}
	return &domain.Publisher{ID: id, Name: name}, nil
}

func (r *PublisherRepository) Delete(ctx context.Context, id int64) error {
	publisherLinks.Lock()
	defer publisherLinks.Unlock()

	err := r.db.Collection("books").FindOne(ctx, bson.M{"publisher_id": id}).Err()
	if err == nil {
		return apperror.ErrConflict
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return err
	}
	result, err := r.db.Collection("publishers").DeleteOne(ctx, bson.M{"id": id})
	if err != nil {
		return err
	}
	if result.DeletedCount == 0 {
		return apperror.ErrNotFound
	}
	return nil
}

func (r *BookRepository) SetPublisher(ctx context.Context, bookID int64, publisherID *int64) error {
	publisherLinks.RLock()
	defer publisherLinks.RUnlock()

	update := bson.M{"$unset": bson.M{"publisher_id": ""}}
	if publisherID != nil {
		err := r.db.Collection("publishers").FindOne(ctx, bson.M{"id": *publisherID}).Err()
		if errors.Is(err, mongo.ErrNoDocuments) {
			return apperror.ErrInvalidReference
		}
		if err != nil {
			return err
		}
		update = bson.M{"$set": bson.M{"publisher_id": *publisherID}}
	}
	result, err := r.db.Collection("books").UpdateOne(ctx, bson.M{"id": bookID}, update)
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return apperror.ErrNotFound
	}
	return nil
}

// SeedPublishers reserves a stable document key for each synthetic publisher.
// Regular publisher names remain non-unique.
type SeedPublishers struct{ *PublisherRepository }

func (r SeedPublishers) Create(ctx context.Context, name string) (*domain.Publisher, error) {
	id, err := nextID(ctx, r.db, "publishers")
	if err != nil {
		return nil, err
	}
	var publisher domain.Publisher
	err = r.db.Collection("publishers").FindOneAndUpdate(ctx,
		bson.M{"_id": "dataset:publisher:" + name},
		bson.M{"$setOnInsert": domain.Publisher{ID: id, Name: name}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)).Decode(&publisher)
	if err != nil {
		return nil, err
	}
	if publisher.Name != name {
		return nil, fmt.Errorf("seed publisher %q has been renamed", name)
	}
	return &publisher, nil
}
