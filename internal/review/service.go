package review

import (
	"book-catalog-api/internal/apperror"
	"book-catalog-api/internal/auth"
	"book-catalog-api/internal/domain"
	"book-catalog-api/internal/repository"
	"context"
)

type Service struct{ repo repository.ReviewRepository }

func NewService(repo repository.ReviewRepository) *Service { return &Service{repo} }

func (s *Service) GetByID(ctx context.Context, id int64) (*domain.Review, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *Service) List(ctx context.Context, userID, bookID int64) ([]domain.Review, error) {
	return s.repo.List(ctx, userID, bookID)
}

func (s *Service) Create(ctx context.Context, bookID int64, c domain.ReviewContent) (*domain.Review, error) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		return nil, apperror.ErrUnauthenticated
	}
	return s.repo.Create(ctx, userID, bookID, c)
}

func (s *Service) authorize(ctx context.Context, id int64, allowAdmin bool) error {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		return apperror.ErrUnauthenticated
	}
	review, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if claims.UserID != review.UserID && !(allowAdmin && claims.Role == "admin") {
		return apperror.ErrForbidden
	}
	return nil
}

func (s *Service) Update(ctx context.Context, id int64, c domain.ReviewContent) (*domain.Review, error) {
	if err := s.authorize(ctx, id, false); err != nil {
		return nil, err
	}
	return s.repo.Update(ctx, id, c)
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	if err := s.authorize(ctx, id, true); err != nil {
		return err
	}
	return s.repo.Delete(ctx, id)
}
