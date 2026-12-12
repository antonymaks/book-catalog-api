package graph

import (
	"errors"
	"strconv"

	"book-catalog-api/graph/model"
	"book-catalog-api/internal/domain"
)

func toGraphQLBook(book domain.Book) *model.Book {
	var publisherID *string
	if book.PublisherID != nil {
		id := strconv.FormatInt(*book.PublisherID, 10)
		publisherID = &id
	}
	description := book.Description

	return &model.Book{
		ID:          strconv.FormatInt(book.ID, 10),
		Title:       book.Title,
		Description: &description,
		PublisherID: publisherID,
		Author: &model.Author{
			ID:   strconv.FormatInt(book.Author.ID, 10),
			Name: book.Author.Name,
		},
	}
}

func toGraphQLAuthor(author domain.Author) *model.Author {
	return &model.Author{
		ID:   strconv.FormatInt(author.ID, 10),
		Name: author.Name,
	}
}

func toGraphQLAuthorWithBooks(
	author domain.AuthorWithBooks,
) *model.Author {
	return &model.Author{
		ID:    strconv.FormatInt(author.ID, 10),
		Name:  author.Name,
		Books: toGraphQLBooks(author.Books),
	}
}

func toGraphQLUser(user domain.User) *model.User {
	return &model.User{
		ID:       strconv.FormatInt(user.ID, 10),
		Username: user.Username,
		Role:     user.Role,
	}
}

func toGraphQLBooks(books []domain.Book) []*model.Book {
	result := make([]*model.Book, 0, len(books))
	for _, book := range books {
		result = append(result, toGraphQLBook(book))
	}
	return result
}

func toGraphQLPublisher(publisher domain.Publisher) *model.Publisher {
	return &model.Publisher{ID: strconv.FormatInt(publisher.ID, 10), Name: publisher.Name}
}

func positiveID(value string) (int64, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}

func optionalReviewID(value *string) (int64, error) {
	if value == nil {
		return 0, nil
	}
	return positiveID(*value)
}

func toGraphQLReview(review domain.Review) *model.Review {
	return &model.Review{ID: strconv.FormatInt(review.ID, 10), UserID: strconv.FormatInt(review.UserID, 10), BookID: strconv.FormatInt(review.BookID, 10), Rating: review.Rating, Text: review.Text}
}

func reviewResult(review *domain.Review, err error) (*model.Review, error) {
	if err != nil {
		return nil, err
	}
	return toGraphQLReview(*review), nil
}
