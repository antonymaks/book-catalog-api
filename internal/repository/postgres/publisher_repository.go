package postgres

import (
	"context"
	"errors"
	"strings"

	"book-catalog-api/internal/apperror"
	"book-catalog-api/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PublisherRepository struct{ db *pgxpool.Pool }

func NewPublisherRepository(db *pgxpool.Pool) *PublisherRepository {
	return &PublisherRepository{db: db}
}

func (r *PublisherRepository) GetAll(ctx context.Context) ([]domain.Publisher, error) {
	rows, err := r.db.Query(ctx, "SELECT id, name FROM publishers ORDER BY id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[domain.Publisher])
}

func scanPublisher(row pgx.Row) (*domain.Publisher, error) {
	var p domain.Publisher
	err := row.Scan(&p.ID, &p.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *PublisherRepository) GetByID(ctx context.Context, id int64) (*domain.Publisher, error) {
	return scanPublisher(r.db.QueryRow(ctx, "SELECT id, name FROM publishers WHERE id=$1", id))
}

func (r *PublisherRepository) Create(ctx context.Context, name string) (*domain.Publisher, error) {
	if strings.TrimSpace(name) == "" {
		return nil, apperror.ErrEmptyPublisherName
	}
	return scanPublisher(r.db.QueryRow(ctx, "INSERT INTO publishers (name) VALUES ($1) RETURNING id, name", name))
}

func (r *PublisherRepository) Update(ctx context.Context, id int64, name string) (*domain.Publisher, error) {
	if strings.TrimSpace(name) == "" {
		return nil, apperror.ErrEmptyPublisherName
	}
	return scanPublisher(r.db.QueryRow(ctx, "UPDATE publishers SET name=$2 WHERE id=$1 RETURNING id, name", id, name))
}

func (r *PublisherRepository) Delete(ctx context.Context, id int64) error {
	result, err := r.db.Exec(ctx, "DELETE FROM publishers WHERE id=$1", id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && (pgErr.Code == "23001" || pgErr.Code == "23503") {
		return apperror.ErrConflict
	}
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return apperror.ErrNotFound
	}
	return nil
}
