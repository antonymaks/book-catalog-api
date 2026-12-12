package apperror

import "errors"

var (
	ErrInvalidReview      = errors.New("rating must be 1 to 5 and text must be nonblank")
	ErrForbidden          = errors.New("forbidden")
	ErrUnauthenticated    = errors.New("authentication required")
	ErrEmptyPublisherName = errors.New("publisher name is required")
	ErrNotFound           = errors.New("not found")
	ErrConflict           = errors.New("conflict")
	ErrInvalidReference   = errors.New("invalid reference")
)
