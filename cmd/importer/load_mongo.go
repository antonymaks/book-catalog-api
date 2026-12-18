package main

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"book-catalog-api/internal/dataset"
	mongorepo "book-catalog-api/internal/repository/mongo"

	"github.com/joho/godotenv"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const mongoInputFile = "data/prepared/books.csv"

type mongoAuthor struct {
	ID   int64  `bson:"id"`
	Name string `bson:"name"`
}

type mongoBook struct {
	ID          int64   `bson:"id"`
	AuthorID    int64   `bson:"author_id"`
	Title       string  `bson:"title"`
	Description *string `bson:"description"`
}

type bookEntry struct {
	title, author, description string
}

func main() {
	if err := importMongoCatalog(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func importMongoCatalog(ctx context.Context) error {
	_ = godotenv.Load()
	url, database := os.Getenv("MONGO_URL"), os.Getenv("MONGO_DATABASE")
	if url == "" || database == "" {
		return fmt.Errorf("MONGO_URL and MONGO_DATABASE must be set")
	}

	file, err := os.Open(mongoInputFile)
	if err != nil {
		return err
	}
	defer file.Close()
	entries, err := readMongoCSV(file)
	if err != nil {
		return fmt.Errorf("read %s: %w", mongoInputFile, err)
	}

	client, err := mongo.Connect(options.Client().ApplyURI(url))
	if err != nil {
		return err
	}
	defer client.Disconnect(ctx)
	db := client.Database(database)
	authors, books := db.Collection("authors"), db.Collection("books")

	authorCount, err := authors.CountDocuments(ctx, bson.D{})
	if err != nil {
		return err
	}
	bookCount, err := books.CountDocuments(ctx, bson.D{})
	if err != nil {
		return err
	}
	if authorCount != 0 || bookCount != 0 {
		if err := verifyMongoCatalog(ctx, authors, books, entries); err != nil {
			return err
		}
	} else if err := insertMongoCatalog(ctx, authors, books, entries); err != nil {
		return err
	}
	if err := mongorepo.InitializeCounters(ctx, db); err != nil {
		return err
	}
	stores := dataset.Stores{
		Books:      mongorepo.NewBookRepository(db),
		Publishers: mongorepo.SeedPublishers{PublisherRepository: mongorepo.NewPublisherRepository(db)},
		Users:      mongorepo.NewUserRepository(db),
		Reviews:    mongorepo.NewReviewRepository(db),
	}
	if err := stores.Import(ctx, "data/prepared"); err != nil {
		return err
	}
	fmt.Printf("Catalog ready: %d books with study dataset.\n", len(entries))
	return nil
}

func readMongoCSV(file io.Reader) ([]bookEntry, error) {
	reader := csv.NewReader(file)
	if _, err := reader.Read(); err != nil { // header
		return nil, err
	}
	var entries []bookEntry
	names := make(map[string]string)
	for {
		record, err := reader.Read()
		if err == io.EOF {
			return entries, nil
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
		key := strings.ToLower(author)
		if _, ok := names[key]; !ok {
			names[key] = author
		}
		entries = append(entries, bookEntry{title, names[key], strings.TrimSpace(record[2])})
	}
}

func verifyMongoCatalog(ctx context.Context, authors, books *mongo.Collection, entries []bookEntry) error {
	expectedAuthors := make(map[string]bool)
	remaining := make(map[bookEntry]int)
	for _, entry := range entries {
		expectedAuthors[entry.author] = true
		remaining[entry]++
	}

	cursor, err := authors.Find(ctx, bson.D{})
	if err != nil {
		return err
	}
	var storedAuthors []mongoAuthor
	if err := cursor.All(ctx, &storedAuthors); err != nil {
		return err
	}
	if len(storedAuthors) != len(expectedAuthors) {
		return fmt.Errorf("каталог отличается от CSV: авторов в БД %d, ожидалось %d", len(storedAuthors), len(expectedAuthors))
	}
	names := make(map[int64]string)
	for _, author := range storedAuthors {
		if !expectedAuthors[author.Name] || names[author.ID] != "" {
			return fmt.Errorf("каталог отличается от CSV: лишняя или изменённая запись автора %q", author.Name)
		}
		names[author.ID] = author.Name
		delete(expectedAuthors, author.Name)
	}

	cursor, err = books.Find(ctx, bson.D{})
	if err != nil {
		return err
	}
	defer cursor.Close(ctx)
	found := 0
	for cursor.Next(ctx) {
		var book mongoBook
		if err := cursor.Decode(&book); err != nil {
			return err
		}
		name, ok := names[book.AuthorID]
		if !ok || book.Description == nil {
			return fmt.Errorf("каталог отличается от CSV: у книги %q отсутствует автор или описание", book.Title)
		}
		entry := bookEntry{book.Title, name, *book.Description}
		if remaining[entry] == 0 {
			return fmt.Errorf("каталог отличается от CSV: лишняя или изменённая запись %q (%s)", book.Title, name)
		}
		remaining[entry]--
		found++
	}
	if err := cursor.Err(); err != nil {
		return err
	}
	if found != len(entries) {
		return fmt.Errorf("каталог отличается от CSV: книг в БД %d, ожидалось %d", found, len(entries))
	}
	return nil
}

func insertMongoCatalog(ctx context.Context, authors, books *mongo.Collection, entries []bookEntry) error {
	if len(entries) == 0 {
		fmt.Println("Пустой каталог соответствует CSV.")
		return nil
	}
	idIndex := mongo.IndexModel{Keys: bson.D{{Key: "id", Value: 1}}, Options: options.Index().SetUnique(true)}
	if _, err := authors.Indexes().CreateOne(ctx, idIndex); err != nil {
		return err
	}
	if _, err := books.Indexes().CreateMany(ctx, []mongo.IndexModel{
		idIndex, {Keys: bson.D{{Key: "author_id", Value: 1}}},
	}); err != nil {
		return err
	}

	ids := make(map[string]int64)
	var authorDocs []mongoAuthor
	bookDocs := make([]mongoBook, 0, len(entries))
	for i, entry := range entries {
		id, ok := ids[entry.author]
		if !ok {
			id = int64(len(authorDocs) + 1)
			ids[entry.author] = id
			authorDocs = append(authorDocs, mongoAuthor{ID: id, Name: entry.author})
		}
		bookDocs = append(bookDocs, mongoBook{
			ID: int64(i + 1), AuthorID: id, Title: entry.title, Description: &entry.description,
		})
	}
	if _, err := authors.InsertMany(ctx, authorDocs); err != nil {
		return fmt.Errorf("insert authors: %w", err)
	}
	if _, err := books.InsertMany(ctx, bookDocs); err != nil {
		return fmt.Errorf("insert books: %w", err)
	}
	fmt.Printf("MongoDB import completed: %d authors, %d books\n", len(authorDocs), len(bookDocs))
	return nil
}
