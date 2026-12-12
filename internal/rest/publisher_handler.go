package rest

import (
	"errors"
	"net/http"
	"strconv"

	"book-catalog-api/internal/apperror"
	"book-catalog-api/internal/repository"
)

type PublisherHandler struct {
	repository repository.PublisherRepository
}

func NewPublisherHandler(repo repository.PublisherRepository) *PublisherHandler {
	return &PublisherHandler{repository: repo}
}

func (h *PublisherHandler) GetAll(w http.ResponseWriter, r *http.Request) {
	publishers, err := h.repository.GetAll(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get publishers")
		return
	}
	writeJSON(w, http.StatusOK, publishers)
}

func (h *PublisherHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid publisher id")
		return
	}
	publisher, err := h.repository.GetByID(r.Context(), id)
	if errors.Is(err, apperror.ErrNotFound) {
		writeError(w, http.StatusNotFound, "publisher not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get publisher")
		return
	}
	writeJSON(w, http.StatusOK, publisher)
}

func writePublisherError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, apperror.ErrEmptyPublisherName), errors.Is(err, apperror.ErrInvalidReference):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, apperror.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, apperror.ErrConflict):
		writeError(w, http.StatusConflict, "publisher is referenced by a book")
	default:
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

type publisherInput struct {
	Name string `json:"name"`
}

func (h *PublisherHandler) Create(w http.ResponseWriter, r *http.Request) {
	var in publisherInput
	if !readJSONInput(w, r, &in, "invalid publisher input") {
		return
	}
	publisher, err := h.repository.Create(r.Context(), in.Name)
	if err != nil {
		writePublisherError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, publisher)
}

func (h *PublisherHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := readPositiveID(w, r.PathValue("id"))
	if !ok {
		return
	}
	var in publisherInput
	if !readJSONInput(w, r, &in, "invalid publisher input") {
		return
	}
	publisher, err := h.repository.Update(r.Context(), id, in.Name)
	if err != nil {
		writePublisherError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, publisher)
}

func (h *PublisherHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := readPositiveID(w, r.PathValue("id"))
	if !ok {
		return
	}
	if err := h.repository.Delete(r.Context(), id); err != nil {
		writePublisherError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

func (h *BookHandler) SetPublisher(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PublisherID int64 `json:"publisher_id"`
	}
	if !readJSONInput(w, r, &in, "invalid publisher input") {
		return
	}
	if in.PublisherID <= 0 {
		writeError(w, http.StatusBadRequest, "invalid publisher id")
		return
	}
	h.changePublisher(w, r, &in.PublisherID)
}

func (h *BookHandler) ClearPublisher(w http.ResponseWriter, r *http.Request) {
	h.changePublisher(w, r, nil)
}

func (h *BookHandler) changePublisher(w http.ResponseWriter, r *http.Request, publisherID *int64) {
	bookID, ok := readPositiveID(w, r.PathValue("id"))
	if !ok {
		return
	}
	if err := h.repository.SetPublisher(r.Context(), bookID, publisherID); err != nil {
		writePublisherError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}
