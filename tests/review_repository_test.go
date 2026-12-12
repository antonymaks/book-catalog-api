//go:build integration

package tests

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"book-catalog-api/internal/apperror"
	"book-catalog-api/internal/database"
	"book-catalog-api/internal/domain"
	"book-catalog-api/internal/repository"
	"book-catalog-api/internal/repository/mongo"
	"book-catalog-api/internal/repository/postgres"
)

type catalogRepos struct {
	publishers repository.PublisherRepository
	books      repository.BookRepository
	authors    repository.AuthorRepository
	users      repository.UserRepository
	reviews    repository.ReviewRepository
}

func withCatalogs(t *testing.T, run func(*testing.T, context.Context, catalogRepos)) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	t.Run("PostgreSQL", func(t *testing.T) {
		pool, err := database.NewPostgresPool(ctx, os.Getenv("DATABASE_URL"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		run(t, ctx, catalogRepos{postgres.NewPublisherRepository(pool), postgres.NewBookRepository(pool), postgres.NewAuthorRepository(pool), postgres.NewUserRepository(pool), postgres.NewReviewRepository(pool)})
	})
	t.Run("MongoDB", func(t *testing.T) {
		client, err := database.NewMongoClient(ctx, os.Getenv("MONGO_URL"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := client.Disconnect(ctx); err != nil {
				t.Error(err)
			}
		})
		db := client.Database(os.Getenv("MONGO_DATABASE"))
		if err := mongo.InitializeCounters(ctx, db); err != nil {
			t.Fatal(err)
		}
		run(t, ctx, catalogRepos{mongo.NewPublisherRepository(db), mongo.NewBookRepository(db), mongo.NewAuthorRepository(db), mongo.NewUserRepository(db), mongo.NewReviewRepository(db)})
	})
}

func TestReviewParents(t *testing.T) {
	withCatalogs(t, func(t *testing.T, ctx context.Context, r catalogRepos) {
		check := func(err, want error) {
			t.Helper()
			if !errors.Is(err, want) {
				t.Fatalf("got %v, want %v", err, want)
			}
		}
		cleanup := func(del func(context.Context, int64) error, id int64) {
			t.Cleanup(func() {
				err := del(ctx, id)
				if err != nil && !errors.Is(err, apperror.ErrNotFound) {
					t.Error(err)
				}
			})
		}
		author, err := r.authors.Create(ctx, domain.CreateAuthorRequest{Name: "Review fixture"})
		check(err, nil)
		cleanup(r.authors.Delete, author.ID)
		book, err := r.books.Create(ctx, domain.CreateBookRequest{Title: "Review fixture", AuthorID: author.ID})
		check(err, nil)
		cleanup(r.books.Delete, book.ID)
		user, err := r.users.Create(ctx, domain.CreateUserRequest{Username: fmt.Sprintf("review-%d", time.Now().UnixNano()), Role: "user", PasswordHash: "unused"})
		check(err, nil)
		cleanup(r.users.Delete, user.ID)
		c := domain.ReviewContent{Rating: 1, Text: "Fixture"}
		_, err = r.reviews.Create(ctx, -1, book.ID, c)
		check(err, apperror.ErrInvalidReference)
		rv, err := r.reviews.Create(ctx, user.ID, book.ID, c)
		check(err, nil)
		cleanup(r.reviews.Delete, rv.ID)
		check(r.users.Delete(ctx, user.ID), apperror.ErrConflict)
		check(r.books.Delete(ctx, book.ID), apperror.ErrConflict)
		check(r.reviews.Delete(ctx, rv.ID), nil)
		check(r.users.Delete(ctx, user.ID), nil)
		check(r.books.Delete(ctx, book.ID), nil)
	})
}
