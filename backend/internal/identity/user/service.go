package user

import (
	"context"
	"uuid"

	"github.com/jethroTLOU/tokigura/internal/core/database"
)

type Service struct {
	repo *repository
}

func NewService(db *database.DB) *Service {
	return &Service{repo: newRepository(db)}
}

func (s *Service) Create(ctx context.Context, u *User) error {
	return s.repo.create(ctx, u)
}

func (s *Service) FindByUsername(ctx context.Context, username string) (*User, error) {
	return s.repo.findByUsername(ctx, username)
}

func (s *Service) FindByID(ctx context.Context, id uuid.UUID) (*User, error) {
	return s.repo.findByID(ctx, id)
}
