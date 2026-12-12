//go:build integration

package tests

import (
	"context"
	"errors"
	"slices"
	"testing"

	"book-catalog-api/internal/apperror"
	"book-catalog-api/internal/domain"
	"book-catalog-api/internal/repository"
)

func TestPublisherRepository(t *testing.T) {
	withCatalogs(t, func(t *testing.T, ctx context.Context, r catalogRepos) {
		checkPublisher(t, ctx, r.publishers, r.books, r.authors)
	})
}

func checkPublisher(t *testing.T, ctx context.Context, publishers repository.PublisherRepository, books repository.BookRepository, authors repository.AuthorRepository) {
	check := func(err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Fatalf("got error %v, want %v", err, want)
		}
	}
	cleanup := func(remove func(context.Context, int64) error, id int64) {
		t.Cleanup(func() {
			if err := remove(ctx, id); err != nil && !errors.Is(err, apperror.ErrNotFound) {
				t.Error(err)
			}
		})
	}
	_, err := publishers.Create(ctx, " \t")
	check(err, apperror.ErrEmptyPublisherName)
	publisher, err := publishers.Create(ctx, "Contract Press")
	check(err, nil)
	cleanup(publishers.Delete, publisher.ID)
	_, err = publishers.Update(ctx, publisher.ID, " ")
	check(err, apperror.ErrEmptyPublisherName)
	renamed, err := publishers.Update(ctx, publisher.ID, "Renamed Press")
	check(err, nil)
	got, err := publishers.GetByID(ctx, publisher.ID)
	check(err, nil)
	if renamed.ID != publisher.ID || renamed.Name != "Renamed Press" || *got != *renamed {
		t.Fatalf("rename: updated %+v, read %+v", renamed, got)
	}
	all, err := publishers.GetAll(ctx)
	check(err, nil)
	if !slices.Contains(all, *got) {
		t.Fatalf("publisher %v missing from list", *got)
	}
	author, err := authors.Create(ctx, domain.CreateAuthorRequest{Name: "Contract Author"})
	check(err, nil)
	cleanup(authors.Delete, author.ID)
	missingID := int64(-1)
	check(books.SetPublisher(ctx, missingID, &publisher.ID), apperror.ErrNotFound)
	var ids []int64
	for _, title := range []string{"First Book", "Second Book"} {
		b, err := books.Create(ctx, domain.CreateBookRequest{AuthorID: author.ID, Title: title, Description: "Publisher contract"})
		check(err, nil)
		cleanup(books.Delete, b.ID)
		check(books.SetPublisher(ctx, b.ID, &missingID), apperror.ErrInvalidReference)
		check(books.SetPublisher(ctx, b.ID, &publisher.ID), nil)
		linked, err := books.GetByID(ctx, b.ID)
		check(err, nil)
		if linked.PublisherID == nil || *linked.PublisherID != publisher.ID {
			t.Fatalf("book %d missing publisher %d", b.ID, publisher.ID)
		}
		ids = append(ids, b.ID)
	}
	for _, id := range ids {
		check(publishers.Delete(ctx, publisher.ID), apperror.ErrConflict)
		check(books.SetPublisher(ctx, id, nil), nil)
		detached, err := books.GetByID(ctx, id)
		check(err, nil)
		if detached.PublisherID != nil {
			t.Fatalf("book %d still linked", id)
		}
	}
	check(publishers.Delete(ctx, publisher.ID), nil)
	_, err = publishers.GetByID(ctx, publisher.ID)
	check(err, apperror.ErrNotFound)
	check(publishers.Delete(ctx, publisher.ID), apperror.ErrNotFound)
}
