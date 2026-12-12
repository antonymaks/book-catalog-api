package postgres

import (
	"context"
	"errors"

	"book-catalog-api/internal/apperror"
	"book-catalog-api/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ReviewRepository struct{ db *pgxpool.Pool }

func NewReviewRepository(db *pgxpool.Pool) *ReviewRepository { return &ReviewRepository{db} }

const reviewColumns = "id, user_id, book_id, rating, text"

func scanReview(row pgx.Row) (*domain.Review, error) {
	var r domain.Review
	err := row.Scan(&r.ID, &r.UserID, &r.BookID, &r.Rating, &r.Text)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (r *ReviewRepository) List(ctx context.Context, userID, bookID int64) ([]domain.Review, error) {
	rows, err := r.db.Query(ctx, "SELECT "+reviewColumns+" FROM reviews WHERE ($1::bigint=0 OR user_id=$1) AND ($2::bigint=0 OR book_id=$2) ORDER BY id", userID, bookID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[domain.Review])
}

func (r *ReviewRepository) GetByID(ctx context.Context, id int64) (*domain.Review, error) {
	return scanReview(r.db.QueryRow(ctx, "SELECT "+reviewColumns+" FROM reviews WHERE id=$1", id))
}

func (r *ReviewRepository) Create(ctx context.Context, userID, bookID int64, c domain.ReviewContent) (*domain.Review, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	review, err := scanReview(r.db.QueryRow(ctx, "INSERT INTO reviews(user_id,book_id,rating,text) VALUES ($1,$2,$3,$4) RETURNING "+reviewColumns, userID, bookID, c.Rating, c.Text))
	var e *pgconn.PgError
	if errors.As(err, &e) {
		switch e.Code {
		case "23505":
			return nil, apperror.ErrConflict
		case "23503":
			return nil, apperror.ErrInvalidReference
		}
	}
	return review, err
}

func (r *ReviewRepository) Update(ctx context.Context, id int64, c domain.ReviewContent) (*domain.Review, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return scanReview(r.db.QueryRow(ctx, "UPDATE reviews SET rating=$2,text=$3 WHERE id=$1 RETURNING "+reviewColumns, id, c.Rating, c.Text))
}

func (r *ReviewRepository) Delete(ctx context.Context, id int64) error {
	result, err := r.db.Exec(ctx, "DELETE FROM reviews WHERE id=$1", id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return apperror.ErrNotFound
	}
	return nil
}

func reviewParentDeleteError(err error) error {
	var e *pgconn.PgError
	if errors.As(err, &e) && (e.Code == "23001" || e.Code == "23503") {
		return apperror.ErrConflict
	}
	return err
}
