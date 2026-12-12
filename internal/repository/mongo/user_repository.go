package mongo

import (
	"context"
	"errors"
	"fmt"

	"book-catalog-api/internal/apperror"
	"book-catalog-api/internal/domain"

	"go.mongodb.org/mongo-driver/v2/bson"
	mongodriver "go.mongodb.org/mongo-driver/v2/mongo"
)

type UserRepository struct {
	db *mongodriver.Database
}

type userDocument struct {
	ID           int64  `bson:"id"`
	Username     string `bson:"username"`
	PasswordHash string `bson:"password_hash"`
	Role         string `bson:"role"`
}

type readingListDocument struct {
	UserID int64 `bson:"user_id"`
	BookID int64 `bson:"book_id"`
}

func NewUserRepository(db *mongodriver.Database) *UserRepository {
	return &UserRepository{
		db: db,
	}
}

func (r *UserRepository) GetAll(
	ctx context.Context,
) ([]domain.User, error) {

	cursor, err := r.db.
		Collection("users").
		Find(ctx, bson.D{})

	if err != nil {
		return nil, fmt.Errorf("failed to get users: %w", err)
	}

	defer cursor.Close(ctx)

	var documents []userDocument

	if err := cursor.All(ctx, &documents); err != nil {
		return nil, fmt.Errorf("failed to decode users: %w", err)
	}

	users := make([]domain.User, 0, len(documents))

	for _, document := range documents {
		users = append(users, domain.User{
			ID:       document.ID,
			Username: document.Username,
			Role:     document.Role,
		})
	}

	return users, nil
}

func (r *UserRepository) GetByID(
	ctx context.Context,
	id int64,
) (*domain.User, error) {

	var document userDocument

	err := r.db.
		Collection("users").
		FindOne(
			ctx,
			bson.D{{Key: "id", Value: id}},
		).
		Decode(&document)

	if errors.Is(err, mongodriver.ErrNoDocuments) {
		return nil, apperror.ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	return &domain.User{
		ID:       document.ID,
		Username: document.Username,
		Role:     document.Role,
	}, nil
}

func (r *UserRepository) GetReadingList(
	ctx context.Context,
	userID int64,
) ([]domain.Book, error) {

	// Проверяем существование пользователя.
	err := r.db.
		Collection("users").
		FindOne(
			ctx,
			bson.D{{Key: "id", Value: userID}},
		).
		Err()

	if errors.Is(err, mongodriver.ErrNoDocuments) {
		return nil, apperror.ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("failed to check user: %w", err)
	}

	pipeline := mongodriver.Pipeline{
		{
			{Key: "$match", Value: bson.D{
				{Key: "user_id", Value: userID},
			}},
		},
		{
			{Key: "$lookup", Value: bson.D{
				{Key: "from", Value: "books"},
				{Key: "localField", Value: "book_id"},
				{Key: "foreignField", Value: "id"},
				{Key: "as", Value: "book"},
			}},
		},
		{
			{Key: "$unwind", Value: "$book"},
		},
		{
			{Key: "$lookup", Value: bson.D{
				{Key: "from", Value: "authors"},
				{Key: "localField", Value: "book.author_id"},
				{Key: "foreignField", Value: "id"},
				{Key: "as", Value: "author"},
			}},
		},
		{
			{Key: "$unwind", Value: "$author"},
		},
		{
			{Key: "$sort", Value: bson.D{
				{Key: "book.id", Value: 1},
			}},
		},
	}

	cursor, err := r.db.
		Collection("reading_list").
		Aggregate(ctx, pipeline)

	if err != nil {
		return nil, fmt.Errorf("failed to get reading list: %w", err)
	}

	defer cursor.Close(ctx)

	type readingListResult struct {
		Book bookDocument `bson:"book"`

		Author struct {
			ID   int64  `bson:"id"`
			Name string `bson:"name"`
		} `bson:"author"`
	}

	var documents []readingListResult

	if err := cursor.All(ctx, &documents); err != nil {
		return nil, fmt.Errorf("failed to decode reading list: %w", err)
	}

	books := make([]domain.Book, 0, len(documents))

	for _, document := range documents {
		books = append(books, domain.Book{
			ID:          document.Book.ID,
			PublisherID: document.Book.PublisherID,
			Title:       document.Book.Title,
			Description: document.Book.Description,
			Author: domain.Author{
				ID:   document.Author.ID,
				Name: document.Author.Name,
			},
		})
	}

	return books, nil
}

func (r *UserRepository) AddToReadingList(
	ctx context.Context,
	userID int64,
	bookID int64,
) error {

	reviewLinks.RLock()
	defer reviewLinks.RUnlock()

	// В PostgreSQL существование пользователя и книги
	// контролируется внешними ключами.
	// MongoDB таких связей не проверяет, поэтому делаем это сами.

	err := r.db.
		Collection("users").
		FindOne(
			ctx,
			bson.D{{Key: "id", Value: userID}},
		).
		Err()

	if errors.Is(err, mongodriver.ErrNoDocuments) {
		return apperror.ErrInvalidReference
	}

	if err != nil {
		return fmt.Errorf("failed to check user: %w", err)
	}

	err = r.db.
		Collection("books").
		FindOne(
			ctx,
			bson.D{{Key: "id", Value: bookID}},
		).
		Err()

	if errors.Is(err, mongodriver.ErrNoDocuments) {
		return apperror.ErrInvalidReference
	}

	if err != nil {
		return fmt.Errorf("failed to check book: %w", err)
	}

	document := readingListDocument{
		UserID: userID,
		BookID: bookID,
	}

	inserted, err := r.db.
		Collection("reading_list").
		InsertOne(ctx, document)

	if mongodriver.IsDuplicateKeyError(err) {
		return apperror.ErrConflict
	}
	if err != nil {
		return fmt.Errorf("failed to add book to reading list: %w", err)
	}

	// A deletion may have finished between the book check and the list insert.
	err = r.db.Collection("books").FindOne(ctx, bson.M{"id": bookID}).Err()
	if errors.Is(err, mongodriver.ErrNoDocuments) {
		if _, err := r.db.Collection("reading_list").DeleteOne(ctx, bson.M{"_id": inserted.InsertedID}); err != nil {
			return err
		}
		return apperror.ErrInvalidReference
	}
	return err
}

func (r *UserRepository) RemoveFromReadingList(
	ctx context.Context,
	userID int64,
	bookID int64,
) error {

	result, err := r.db.
		Collection("reading_list").
		DeleteOne(
			ctx,
			bson.D{
				{Key: "user_id", Value: userID},
				{Key: "book_id", Value: bookID},
			},
		)

	if err != nil {
		return fmt.Errorf(
			"failed to remove book from reading list: %w",
			err,
		)
	}

	if result.DeletedCount == 0 {
		return apperror.ErrNotFound
	}

	return nil
}

func (r *UserRepository) GetByUsername(
	ctx context.Context,
	username string,
) (*domain.UserWithPassword, error) {

	var document userDocument

	err := r.db.
		Collection("users").
		FindOne(
			ctx,
			bson.D{
				{Key: "username", Value: username},
			},
		).
		Decode(&document)

	if errors.Is(err, mongodriver.ErrNoDocuments) {
		return nil, apperror.ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf(
			"failed to get user by username: %w",
			err,
		)
	}

	return &domain.UserWithPassword{
		ID:           document.ID,
		Username:     document.Username,
		PasswordHash: document.PasswordHash,
		Role:         document.Role,
	}, nil
}

func (r *UserRepository) Create(
	ctx context.Context,
	input domain.CreateUserRequest,
) (*domain.User, error) {

	id, err := nextID(ctx, r.db, "users")
	if err != nil {
		return nil, err
	}

	document := userDocument{
		ID:           id,
		Username:     input.Username,
		PasswordHash: input.PasswordHash,
		Role:         input.Role,
	}

	_, err = r.db.
		Collection("users").
		InsertOne(
			ctx,
			document,
		)

	if mongodriver.IsDuplicateKeyError(err) {
		return nil, apperror.ErrConflict
	}

	if err != nil {
		return nil, fmt.Errorf(
			"failed to create user: %w",
			err,
		)
	}

	return &domain.User{
		ID:       document.ID,
		Username: document.Username,
		Role:     document.Role,
	}, nil
}

func (r *UserRepository) Delete(ctx context.Context, id int64) error {
	reviewLinks.Lock()
	defer reviewLinks.Unlock()
	if err := checkNoReviews(ctx, r.db, "user_id", id); err != nil {
		return err
	}
	result, err := r.db.Collection("users").DeleteOne(ctx, bson.M{"id": id})
	if err != nil {
		return err
	}
	if _, err = r.db.Collection("reading_list").DeleteMany(ctx, bson.M{"user_id": id}); err != nil {
		return err
	}
	if result.DeletedCount == 0 {
		return apperror.ErrNotFound
	}
	return nil
}
