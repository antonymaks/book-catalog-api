package repository

import (
	"context"

	"book-catalog-api/internal/domain"
)

type BookRepository interface {
	SetPublisher(ctx context.Context, bookID int64, publisherID *int64) error

	GetAll(
		ctx context.Context,
		filter domain.BookFilter,
	) ([]domain.Book, error)

	GetByID(
		ctx context.Context,
		id int64,
	) (*domain.Book, error)

	Create(
		ctx context.Context,
		input domain.CreateBookRequest,
	) (*domain.Book, error)

	Update(
		ctx context.Context,
		id int64,
		input domain.UpdateBookRequest,
	) (*domain.Book, error)

	Delete(
		ctx context.Context,
		id int64,
	) error
}

type AuthorRepository interface {
	GetAll(
		ctx context.Context,
	) ([]domain.Author, error)

	GetByID(
		ctx context.Context,
		id int64,
	) (*domain.AuthorWithBooks, error)

	Create(
		ctx context.Context,
		input domain.CreateAuthorRequest,
	) (*domain.Author, error)

	Update(
		ctx context.Context,
		id int64,
		input domain.UpdateAuthorRequest,
	) (*domain.Author, error)

	Delete(
		ctx context.Context,
		id int64,
	) error
}

type UserRepository interface {
	Delete(ctx context.Context, id int64) error
	GetAll(
		ctx context.Context,
	) ([]domain.User, error)

	GetByID(
		ctx context.Context,
		id int64,
	) (*domain.User, error)

	GetReadingList(
		ctx context.Context,
		userID int64,
	) ([]domain.Book, error)

	AddToReadingList(
		ctx context.Context,
		userID int64,
		bookID int64,
	) error

	RemoveFromReadingList(
		ctx context.Context,
		userID int64,
		bookID int64,
	) error

	GetByUsername(
		ctx context.Context,
		username string,
	) (*domain.UserWithPassword, error)

	Create(
		ctx context.Context,
		input domain.CreateUserRequest,
	) (*domain.User, error)
}

type PublisherRepository interface {
	GetAll(ctx context.Context) ([]domain.Publisher, error)
	GetByID(ctx context.Context, id int64) (*domain.Publisher, error)
	Create(ctx context.Context, name string) (*domain.Publisher, error)
	Update(ctx context.Context, id int64, name string) (*domain.Publisher, error)
	Delete(ctx context.Context, id int64) error
}

type ReviewRepository interface {
	List(ctx context.Context, userID, bookID int64) ([]domain.Review, error)
	GetByID(ctx context.Context, id int64) (*domain.Review, error)
	Create(ctx context.Context, userID, bookID int64, content domain.ReviewContent) (*domain.Review, error)
	Update(ctx context.Context, id int64, content domain.ReviewContent) (*domain.Review, error)
	Delete(ctx context.Context, id int64) error
}
