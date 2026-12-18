package dataset

import (
	"context"
	"errors"
	"fmt"

	"book-catalog-api/internal/apperror"
	"book-catalog-api/internal/domain"
	"book-catalog-api/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

// ReaderPassword is the public demo credential for the ordinary study accounts.
const ReaderPassword = "study-reader-demo"

type Stores struct {
	Books      repository.BookRepository
	Publishers interface {
		GetAll(context.Context) ([]domain.Publisher, error)
		Create(context.Context, string) (*domain.Publisher, error)
	}
	Users   repository.UserRepository
	Reviews repository.ReviewRepository
}

func (s Stores) Import(ctx context.Context, dir string) error {
	m, err := loadManifest(dir)
	if err != nil {
		return err
	}
	books, err := s.Books.GetAll(ctx, domain.BookFilter{})
	if err != nil {
		return err
	}
	byKey := make(map[bookKey]domain.Book, len(books))
	for _, book := range books {
		key := bookKey{book.Title, book.Author.Name}
		if _, found := byKey[key]; found {
			return fmt.Errorf("ambiguous book %v", key)
		}
		byKey[key] = book
	}
	for _, item := range m.books {
		if _, found := byKey[item.book]; !found {
			return fmt.Errorf("missing book %v", item.book)
		}
	}
	if err := s.linkPublishers(ctx, m.books, byKey); err != nil {
		return err
	}
	readerIDs := make(map[string]int64, len(m.readers))
	for _, name := range m.readers {
		id, err := s.reader(ctx, name)
		if err != nil {
			return fmt.Errorf("reader %q: %w", name, err)
		}
		readerIDs[name] = id
	}
	return s.importReviews(ctx, m.reviews, byKey, readerIDs)
}

func (s Stores) linkPublishers(ctx context.Context, items []assignment, books map[bookKey]domain.Book) error {
	publishers, err := s.Publishers.GetAll(ctx)
	if err != nil {
		return err
	}
	byName := map[string][]int64{}
	for _, p := range publishers {
		byName[p.Name] = append(byName[p.Name], p.ID)
	}
	for _, item := range items {
		book := books[item.book]
		ids := byName[item.publisher]
		if len(ids) > 1 {
			return fmt.Errorf("ambiguous publisher %q", item.publisher)
		}
		if book.PublisherID != nil {
			if item.publisher == "" || len(ids) != 1 || *book.PublisherID != ids[0] {
				return fmt.Errorf("publisher of %v differs from dataset", item.book)
			}
			continue
		}
		if item.publisher == "" {
			continue
		}
		if len(ids) == 0 {
			publisher, err := s.Publishers.Create(ctx, item.publisher)
			if err != nil {
				return fmt.Errorf("publisher %q: %w", item.publisher, err)
			}
			ids = []int64{publisher.ID}
			byName[item.publisher] = ids
		}
		if err := s.Books.SetPublisher(ctx, book.ID, &ids[0]); err != nil {
			return fmt.Errorf("link publisher to %v: %w", item.book, err)
		}
	}
	return nil
}

func (s Stores) reader(ctx context.Context, name string) (int64, error) {
	existing, err := s.Users.GetByUsername(ctx, name)
	if err == nil {
		if existing.Role != "user" || bcrypt.CompareHashAndPassword([]byte(existing.PasswordHash), []byte(ReaderPassword)) != nil {
			return 0, fmt.Errorf("existing account has different role or credentials")
		}
		return existing.ID, nil
	}
	if !errors.Is(err, apperror.ErrNotFound) {
		return 0, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(ReaderPassword), bcrypt.DefaultCost)
	if err != nil {
		return 0, err
	}
	user, err := s.Users.Create(ctx, domain.CreateUserRequest{Username: name, PasswordHash: string(hash), Role: "user"})
	if err != nil {
		return 0, err
	}
	return user.ID, nil
}

func (s Stores) importReviews(ctx context.Context, items []seedReview, books map[bookKey]domain.Book, readers map[string]int64) error {
	type pair struct{ user, book int64 }
	reviews, err := s.Reviews.List(ctx, 0, 0)
	if err != nil {
		return err
	}
	existing := make(map[pair]domain.ReviewContent, len(reviews))
	for _, r := range reviews {
		existing[pair{r.UserID, r.BookID}] = r.ReviewContent
	}
	for _, item := range items {
		key := pair{readers[item.username], books[item.book].ID}
		if content, found := existing[key]; found {
			if content != item.content {
				return fmt.Errorf("review by %s for %v differs from dataset", item.username, item.book)
			}
			continue
		}
		if _, err := s.Reviews.Create(ctx, key.user, key.book, item.content); err != nil {
			return fmt.Errorf("review by %s for %v: %w", item.username, item.book, err)
		}
	}
	return nil
}
