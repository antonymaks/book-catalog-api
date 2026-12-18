package main

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"book-catalog-api/internal/database"
	"book-catalog-api/internal/dataset"
	"book-catalog-api/internal/repository/postgres"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

const inputFile = "data/prepared/books.csv"

type catalogBook struct {
	title, author, description string
}

func main() {
	if err := importCatalog(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func importCatalog(ctx context.Context) error {
	_ = godotenv.Load()
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return fmt.Errorf("DATABASE_URL is not set")
	}

	file, err := os.Open(inputFile)
	if err != nil {
		return err
	}
	defer file.Close()

	books, err := readBooks(file)
	if err != nil {
		return fmt.Errorf("read %s: %w", inputFile, err)
	}

	db, err := database.NewPostgresPool(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Keep the initial check and the import atomic with respect to other catalog writers.
	if _, err := tx.Exec(ctx, "LOCK TABLE authors, books, publishers, users, reviews IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return err
	}

	var authorCount int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM authors").Scan(&authorCount); err != nil {
		return err
	}
	// The foreign key on books.author_id guarantees that no books exist without authors.
	if authorCount > 0 {
		if err := verifyCatalog(ctx, tx, books, authorCount); err != nil {
			return err
		}
	} else if err := insertBooks(ctx, tx, books); err != nil {
		return err
	}
	stores := dataset.Stores{
		Books:      postgres.NewBookRepository(tx),
		Publishers: postgres.NewPublisherRepository(tx),
		Users:      postgres.NewUserRepository(tx),
		Reviews:    postgres.NewReviewRepository(tx),
	}
	if err := stores.Import(ctx, "data/prepared"); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Printf("Catalog ready: %d books with study dataset.\n", len(books))
	return nil
}

func insertBooks(ctx context.Context, tx pgx.Tx, books []catalogBook) error {
	ids := make(map[string]int64)
	for _, book := range books {
		id, ok := ids[book.author]
		if !ok {
			err := tx.QueryRow(ctx, "INSERT INTO authors (name) VALUES ($1) RETURNING id", book.author).Scan(&id)
			if err != nil {
				return fmt.Errorf("insert author %q: %w", book.author, err)
			}
			ids[book.author] = id
		}
		_, err := tx.Exec(ctx, "INSERT INTO books (author_id, title, description) VALUES ($1, $2, $3)",
			id, book.title, book.description)
		if err != nil {
			return fmt.Errorf("insert book %q: %w", book.title, err)
		}
	}
	return nil
}

func readBooks(file io.Reader) ([]catalogBook, error) {
	reader := csv.NewReader(file)
	if _, err := reader.Read(); err != nil { // header
		return nil, err
	}

	var books []catalogBook
	authorNames := make(map[string]string)
	for {
		record, err := reader.Read()
		if err == io.EOF {
			return books, nil
		}
		if err != nil {
			return nil, err
		}
		if len(record) < 3 {
			continue
		}
		title, author := strings.TrimSpace(record[0]), strings.TrimSpace(record[1])
		if title == "" || author == "" {
			continue
		}
		// Preserve the first spelling, as in the original case-insensitive author import.
		key := strings.ToLower(author)
		if _, ok := authorNames[key]; !ok {
			authorNames[key] = author
		}
		books = append(books, catalogBook{title, authorNames[key], strings.TrimSpace(record[2])})
	}
}

func verifyCatalog(ctx context.Context, tx pgx.Tx, books []catalogBook, authorCount int) error {
	authors := make(map[string]bool)
	remaining := make(map[catalogBook]int)
	for _, book := range books {
		authors[book.author] = true
		remaining[book]++
	}
	if authorCount != len(authors) {
		return fmt.Errorf("каталог отличается от CSV: авторов в БД %d, ожидалось %d", authorCount, len(authors))
	}

	rows, err := tx.Query(ctx, "SELECT b.title, a.name, b.description FROM books b JOIN authors a ON a.id = b.author_id")
	if err != nil {
		return err
	}
	defer rows.Close()

	found := 0
	for rows.Next() {
		var book catalogBook
		var description *string
		if err := rows.Scan(&book.title, &book.author, &description); err != nil {
			return err
		}
		if description == nil {
			return fmt.Errorf("каталог отличается от CSV: у книги %q описание NULL", book.title)
		}
		book.description = *description
		if remaining[book] == 0 {
			return fmt.Errorf("каталог отличается от CSV: лишняя или изменённая запись %q (%s)", book.title, book.author)
		}
		remaining[book]--
		found++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if found != len(books) {
		return fmt.Errorf("каталог отличается от CSV: книг в БД %d, ожидалось %d", found, len(books))
	}
	return nil
}
