package rest

import (
	"errors"
	"net/http"

	"book-catalog-api/internal/apperror"
	"book-catalog-api/internal/auth"
	"book-catalog-api/internal/domain"
	"book-catalog-api/internal/review"
)

type reviewHandler struct{ reviews *review.Service }

func RegisterReviewRoutes(mux *http.ServeMux, reviews *review.Service, authService *auth.Service) {
	h := reviewHandler{reviews}
	mux.HandleFunc("GET /reviews", h.list)
	mux.HandleFunc("GET /reviews/{id}", h.get)
	mux.Handle("POST /reviews", authService.Middleware(http.HandlerFunc(h.create)))
	mux.Handle("PUT /reviews/{id}", authService.Middleware(http.HandlerFunc(h.update)))
	mux.Handle("DELETE /reviews/{id}", authService.Middleware(http.HandlerFunc(h.delete)))
}

func writeReviewError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, apperror.ErrInvalidReview), errors.Is(err, apperror.ErrInvalidReference):
		status = http.StatusBadRequest
	case errors.Is(err, apperror.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, apperror.ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, apperror.ErrForbidden):
		status = http.StatusForbidden
	case errors.Is(err, apperror.ErrUnauthenticated):
		status = http.StatusUnauthorized
	default:
		writeError(w, status, "internal server error")
		return
	}
	writeError(w, status, err.Error())
}

func (h reviewHandler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var userID, bookID int64
	for key, id := range map[string]*int64{"user_id": &userID, "book_id": &bookID} {
		if q.Has(key) {
			v, ok := readPositiveID(w, q.Get(key))
			if !ok {
				return
			}
			*id = v
		}
	}
	result, err := h.reviews.List(r.Context(), userID, bookID)
	if err != nil {
		writeReviewError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h reviewHandler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := readPositiveID(w, r.PathValue("id"))
	if !ok {
		return
	}
	result, err := h.reviews.GetByID(r.Context(), id)
	if err != nil {
		writeReviewError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h reviewHandler) create(w http.ResponseWriter, r *http.Request) {
	var input struct {
		BookID int64 `json:"book_id"`
		domain.ReviewContent
	}
	if !readJSONInput(w, r, &input, "invalid review input") {
		return
	}
	if input.BookID <= 0 {
		writeError(w, http.StatusBadRequest, "invalid book id")
		return
	}
	result, err := h.reviews.Create(r.Context(), input.BookID, input.ReviewContent)
	if err != nil {
		writeReviewError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (h reviewHandler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := readPositiveID(w, r.PathValue("id"))
	if !ok {
		return
	}
	var c domain.ReviewContent
	if !readJSONInput(w, r, &c, "invalid review input") {
		return
	}
	result, err := h.reviews.Update(r.Context(), id, c)
	if err != nil {
		writeReviewError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h reviewHandler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := readPositiveID(w, r.PathValue("id"))
	if !ok {
		return
	}
	err := h.reviews.Delete(r.Context(), id)
	if err != nil {
		writeReviewError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}
