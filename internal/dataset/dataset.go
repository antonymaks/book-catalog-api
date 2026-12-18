// Package dataset loads the shared, synthetic extension of the book catalog.
package dataset

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"book-catalog-api/internal/domain"
)

type bookKey struct{ title, author string }
type assignment struct {
	book      bookKey
	publisher string
}
type seedReview struct {
	book     bookKey
	username string
	content  domain.ReviewContent
}
type manifest struct {
	books   []assignment
	reviews []seedReview
	readers []string
}

func readCSV(path string, header []string, consume func([]string) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	r := csv.NewReader(f)
	fields, err := r.Read()
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if !slices.Equal(fields, header) {
		return fmt.Errorf("%s: expected columns %v", path, header)
	}
	for line := 2; ; line++ {
		row, err := r.Read()
		if err == io.EOF {
			return nil
		}
		if err == nil {
			err = consume(row)
		}
		if err != nil {
			return fmt.Errorf("%s, row %d: %w", path, line, err)
		}
	}
}

func loadManifest(dir string) (manifest, error) {
	var m manifest
	catalog := map[bookKey]bool{}
	publishers := map[string]int{}
	err := readCSV(filepath.Join(dir, "book_publishers.csv"), []string{"title", "author", "publisher"}, func(row []string) error {
		key := bookKey{row[0], row[1]}
		if key.title == "" || key.author == "" || catalog[key] {
			return fmt.Errorf("empty or duplicate book key: %v", key)
		}
		name := row[2]
		if strings.TrimSpace(name) != name {
			return fmt.Errorf("unexpected whitespace in publisher %q", name)
		}
		catalog[key] = true
		publishers[name]++
		m.books = append(m.books, assignment{key, name})
		return nil
	})
	if err != nil {
		return m, err
	}
	if len(catalog) != 100 || publishers[""] != 10 || len(publishers) != 11 {
		return m, fmt.Errorf("expected 100 books, 10 publishers and 10 unassigned books")
	}
	for name, count := range publishers {
		if name != "" && count != 9 {
			return m, fmt.Errorf("%q: expected 9 books, got %d", name, count)
		}
	}

	byBook := map[bookKey]map[string]bool{}
	byReader := map[string]int{}
	err = readCSV(filepath.Join(dir, "reviews.csv"), []string{"title", "author", "username", "rating", "text"}, func(row []string) error {
		key := bookKey{row[0], row[1]}
		if !catalog[key] {
			return fmt.Errorf("unknown book %v", key)
		}
		username := row[2]
		if byBook[key][username] {
			return fmt.Errorf("duplicate review for %v by %q", key, username)
		}
		rating, err := strconv.ParseInt(row[3], 10, 32)
		if err != nil {
			return err
		}
		content := domain.ReviewContent{Rating: int32(rating), Text: row[4]}
		if err := content.Validate(); err != nil {
			return err
		}
		if byBook[key] == nil {
			byBook[key] = map[string]bool{}
		}
		byBook[key][username] = true
		byReader[username]++
		m.reviews = append(m.reviews, seedReview{key, username, content})
		return nil
	})
	if err != nil {
		return m, err
	}
	if len(byBook) != 50 || len(byReader) != 100 || len(m.reviews) != 200 {
		return m, fmt.Errorf("expected 200 reviews for 50 books by 100 readers")
	}
	for book, readers := range byBook {
		if len(readers) != 4 {
			return m, fmt.Errorf("%v: expected 4 reviews", book)
		}
	}
	for i := 1; i <= 100; i++ {
		name := fmt.Sprintf("study-reader-%03d", i)
		if byReader[name] != 2 {
			return m, fmt.Errorf("%s: expected 2 reviews", name)
		}
		m.readers = append(m.readers, name)
	}
	return m, nil
}
