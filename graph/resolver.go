package graph

import (
	"context"
	"errors"

	"book-catalog-api/graph/model"
	"book-catalog-api/internal/auth"
	"book-catalog-api/internal/repository"
	"book-catalog-api/internal/review"
)

type Resolver struct {
	ReviewsService      *review.Service
	PublisherRepository repository.PublisherRepository
	BookRepository      repository.BookRepository
	AuthorRepository    repository.AuthorRepository
	UserRepository      repository.UserRepository
}

func requireAdmin(ctx context.Context) error {
	role, ok := auth.RoleFromContext(ctx)

	if !ok {
		return errors.New("authentication required")
	}

	if role != "admin" {
		return errors.New("admin access required")
	}

	return nil
}

func (r *Resolver) readingList(ctx context.Context, userID int64) ([]*model.Book, error) {
	books, err := r.UserRepository.GetReadingList(ctx, userID)
	if err != nil {
		return nil, err
	}
	return toGraphQLBooks(books), nil
}
