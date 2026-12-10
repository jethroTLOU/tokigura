package user

import (
	"context"
	"fmt"
	"uuid"

	"github.com/jethroTLOU/tokigura/internal/core/database"
)

type Repository struct {
	db *database.DB
}

func NewRepository(db *database.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, u *User) error {
	_, err := r.db.Conn(ctx).NewInsert().Model(u).Exec(ctx)
	if err != nil {
		if database.IsUniqueViolation(err) {
			return ErrAlreadyExists.Wrap(err)
		}
		return fmt.Errorf("insert user: %w", err)
	}
	return nil
}

func (r *Repository) FindByUsername(ctx context.Context, username string) (*User, error) {
	u := new(User)
	err := r.db.Conn(ctx).NewSelect().Model(u).Where("username = ?", username).Scan(ctx)
	if err != nil {
		if database.IsNotFound(err) {
			return nil, ErrNotFound.Wrap(err)
		}
		return nil, fmt.Errorf("select user by username: %w", err)
	}
	return u, nil
}

func (r *Repository) FindByID(ctx context.Context, id uuid.UUID) (*User, error) {
	u := new(User)
	err := r.db.Conn(ctx).NewSelect().Model(u).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if database.IsNotFound(err) {
			return nil, ErrNotFound.Wrap(err)
		}
		return nil, fmt.Errorf("select user by id: %w", err)
	}
	return u, nil
}
