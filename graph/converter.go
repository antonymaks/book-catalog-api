package graph

import (
	"strconv"

	"book-catalog-api/graph/model"
	"book-catalog-api/internal/domain"
)

func toGraphQLBook(book domain.Book) *model.Book {
	description := book.Description

	return &model.Book{
		ID:          strconv.FormatInt(book.ID, 10),
		Title:       book.Title,
		Description: &description,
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
