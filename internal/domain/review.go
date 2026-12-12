package domain

import (
	"book-catalog-api/internal/apperror"
	"strings"
)

type Review struct {
	ID            int64 `json:"id" bson:"id"`
	UserID        int64 `json:"user_id" bson:"user_id" db:"user_id"`
	BookID        int64 `json:"book_id" bson:"book_id" db:"book_id"`
	ReviewContent `bson:",inline"`
}

type ReviewContent struct {
	Rating int32  `json:"rating" bson:"rating"`
	Text   string `json:"text" bson:"text"`
}

func (c ReviewContent) Validate() error {
	if c.Rating < 1 || c.Rating > 5 || strings.TrimSpace(c.Text) == "" {
		return apperror.ErrInvalidReview
	}
	return nil
}
