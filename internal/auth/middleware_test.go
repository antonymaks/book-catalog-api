package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"book-catalog-api/internal/domain"
)

func TestReadingListOwner(t *testing.T) {
	s := NewService(nil, "test-secret", "mongo")
	owner, err := s.generateToken(domain.User{ID: 2, Role: "user"})
	if err != nil {
		t.Fatal(err)
	}
	admin, err := s.generateToken(domain.User{ID: 1, Role: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	otherDB, err := NewService(nil, "test-secret", "postgres").generateToken(domain.User{ID: 2, Role: "user"})
	if err != nil {
		t.Fatal(err)
	}
	handler := s.RequireOwner(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	for _, tc := range []struct {
		name, token, id string
		want            int
	}{
		{"owner", owner, "2", http.StatusNoContent},
		{"different owner", owner, "3", http.StatusForbidden},
		{"admin personal list", admin, "2", http.StatusForbidden},
		{"anonymous", "", "2", http.StatusUnauthorized},
		{"other database", otherDB, "2", http.StatusUnauthorized},
		{"invalid id", owner, "bad", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.SetPathValue("id", tc.id)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Fatalf("got %d, want %d", w.Code, tc.want)
			}
		})
	}
}
