package graph

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"book-catalog-api/internal/auth"
	"book-catalog-api/internal/domain"
	"book-catalog-api/internal/repository"
	"github.com/99designs/gqlgen/graphql/handler"
)

var testAuthor = domain.Author{ID: 9, Name: "Test author"}
var testBook = domain.Book{ID: 11, Title: "Test book", Author: testAuthor}

type fixtureBooks struct{ repository.BookRepository }

func (fixtureBooks) GetAll(_ context.Context, f domain.BookFilter) ([]domain.Book, error) {
	if f.AuthorID == testAuthor.ID {
		return []domain.Book{testBook}, nil
	}
	return nil, nil
}

type fixtureAuthors struct{ repository.AuthorRepository }

func (fixtureAuthors) GetAll(context.Context) ([]domain.Author, error) {
	return []domain.Author{testAuthor}, nil
}

type fixtureUsers struct{ repository.UserRepository }

func (fixtureUsers) Create(_ context.Context, in domain.CreateUserRequest) (*domain.User, error) {
	return &domain.User{ID: 7, Username: in.Username, Role: "user"}, nil
}
func (fixtureUsers) GetByID(_ context.Context, id int64) (*domain.User, error) {
	return &domain.User{ID: id, Role: "user"}, nil
}
func (fixtureUsers) GetReadingList(_ context.Context, id int64) ([]domain.Book, error) {
	return []domain.Book{testBook}, nil
}

func TestNestedRelations(t *testing.T) {
	users := fixtureUsers{}
	service := auth.NewService(users, "fixture-secret", "mongo")
	owner, err := service.Register(context.Background(), auth.RegisterInput{Username: "reader", Password: "fixture-password"})
	if err != nil {
		t.Fatal(err)
	}
	r := &Resolver{UserRepository: users, AuthorRepository: fixtureAuthors{}, BookRepository: fixtureBooks{}}
	server := service.OptionalMiddleware(handler.NewDefaultServer(NewExecutableSchema(Config{Resolvers: r})))
	for _, tc := range []struct {
		name, query, token, wantJSON, wantError string
	}{
		{"authors with books", "{ authors { books { id author { books { id } } } } }", "", `{"authors":[{"books":[{"id":"11","author":{"books":[{"id":"11"}]}}]}]}`, ""},
		{"public profile", `{ user(id:"8"){ id } }`, "", `{"user":{"id":"8"}}`, ""},
		{"own list", `{ user(id:"7"){ readingList { id } } }`, owner.Token, `{"user":{"readingList":[{"id":"11"}]}}`, ""},
		{"anonymous list", `{ user(id:"7"){ readingList { id } } }`, "", `{"user":null}`, "authentication required"},
		{"other list", `{ user(id:"8"){ readingList { id } } }`, owner.Token, `{"user":null}`, "forbidden"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, err := json.Marshal(map[string]string{"query": tc.query})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/graphql", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			w := httptest.NewRecorder()
			server.ServeHTTP(w, req)
			var result struct {
				Data   any
				Errors []struct{ Message string }
			}
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			var want any
			if err := json.Unmarshal([]byte(tc.wantJSON), &want); err != nil {
				t.Fatal(err)
			}
			if w.Code != http.StatusOK || !reflect.DeepEqual(result.Data, want) {
				t.Fatalf("unexpected result: %d %s", w.Code, w.Body.String())
			}
			if tc.wantError == "" {
				if len(result.Errors) > 0 {
					t.Fatal(result.Errors)
				}
			} else if len(result.Errors) != 1 || result.Errors[0].Message != tc.wantError {
				t.Fatalf("unexpected errors: %v", result.Errors)
			}
		})
	}
}
