package mongo

import (
	"context"
	"errors"
	"sync"

	"book-catalog-api/internal/apperror"
	"book-catalog-api/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type ReviewRepository struct{ db *mongo.Database }

func NewReviewRepository(db *mongo.Database) *ReviewRepository { return &ReviewRepository{db} }

// Compose uses one application writer. Parent deletion and checked review insertion
// share this lock across repository handles in that process.
var reviewLinks sync.RWMutex

func checkNoReviews(ctx context.Context, db *mongo.Database, field string, id int64) error {
	err := db.Collection("reviews").FindOne(ctx, bson.M{field: id}).Err()
	if err == nil {
		return apperror.ErrConflict
	}
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil
	}
	return err
}

func (r *ReviewRepository) List(ctx context.Context, userID, bookID int64) ([]domain.Review, error) {
	filter := bson.M{}
	if userID != 0 {
		filter["user_id"] = userID
	}
	if bookID != 0 {
		filter["book_id"] = bookID
	}
	cur, err := r.db.Collection("reviews").Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "id", Value: 1}}))
	if err != nil {
		return nil, err
	}
	reviews := []domain.Review{}
	if err := cur.All(ctx, &reviews); err != nil {
		return nil, err
	}
	return reviews, nil
}

func decodeReview(row *mongo.SingleResult) (*domain.Review, error) {
	var review domain.Review
	err := row.Decode(&review)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, apperror.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &review, nil
}

func (r *ReviewRepository) GetByID(ctx context.Context, id int64) (*domain.Review, error) {
	return decodeReview(r.db.Collection("reviews").FindOne(ctx, bson.M{"id": id}))
}

func (r *ReviewRepository) Create(ctx context.Context, userID, bookID int64, c domain.ReviewContent) (*domain.Review, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	reviewLinks.RLock()
	defer reviewLinks.RUnlock()
	for collection, id := range map[string]int64{"users": userID, "books": bookID} {
		err := r.db.Collection(collection).FindOne(ctx, bson.M{"id": id}).Err()
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, apperror.ErrInvalidReference
		}
		if err != nil {
			return nil, err
		}
	}
	id, err := nextID(ctx, r.db, "reviews")
	if err != nil {
		return nil, err
	}
	review := domain.Review{ID: id, UserID: userID, BookID: bookID, ReviewContent: c}
	_, err = r.db.Collection("reviews").InsertOne(ctx, review)
	if mongo.IsDuplicateKeyError(err) {
		return nil, apperror.ErrConflict
	}
	if err != nil {
		return nil, err
	}
	return &review, nil
}

func (r *ReviewRepository) Update(ctx context.Context, id int64, c domain.ReviewContent) (*domain.Review, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return decodeReview(r.db.Collection("reviews").FindOneAndUpdate(ctx, bson.M{"id": id}, bson.M{"$set": c}, options.FindOneAndUpdate().SetReturnDocument(options.After)))
}

func (r *ReviewRepository) Delete(ctx context.Context, id int64) error {
	result, err := r.db.Collection("reviews").DeleteOne(ctx, bson.M{"id": id})
	if err != nil {
		return err
	}
	if result.DeletedCount == 0 {
		return apperror.ErrNotFound
	}
	return nil
}
