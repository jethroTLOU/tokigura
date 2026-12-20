package user

import (
	"context"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/jethroTLOU/tokigura/internal/core/database"
)

const userColumns = `id, email, username, role, password, avatar, created_at, updated_at`

type repository struct {
	db *database.DB
}

func newRepository(db *database.DB) *repository {
	return &repository{db: db}
}

func (r *repository) create(ctx context.Context, u *User) error {
	const query = `
		INSERT INTO users (id, email, username, role, password, avatar)
		VALUES ($1, $2, $3, $4, $5, $6)`

	_, err := r.db.Conn(ctx).Exec(
		ctx,
		query,
		u.ID,
		u.Email,
		u.Username,
		u.Role,
		u.Password,
		u.Avatar,
	)
	if err != nil {
		if database.IsUniqueViolation(err) {
			return ErrAlreadyExists.Wrap(err)
		}

		return fmt.Errorf("insert user: %w", err)
	}

	return nil
}

func (r *repository) findByUsername(ctx context.Context, username string) (*User, error) {
	const query = `SELECT ` + userColumns + ` FROM users WHERE LOWER(username) = LOWER($1)`

	u, err := scanUser(r.db.Conn(ctx).QueryRow(ctx, query, username))
	if err != nil {
		if database.IsNotFound(err) {
			return nil, ErrNotFound.Wrap(err)
		}

		return nil, fmt.Errorf("select user by username: %w", err)
	}

	return u, nil
}

func (r *repository) findByID(ctx context.Context, id uuid.UUID) (*User, error) {
	const query = `SELECT ` + userColumns + ` FROM users WHERE id = $1`

	u, err := scanUser(r.db.Conn(ctx).QueryRow(ctx, query, id))
	if err != nil {
		if database.IsNotFound(err) {
			return nil, ErrNotFound.Wrap(err)
		}

		return nil, fmt.Errorf("select user by id: %w", err)
	}

	return u, nil
}

func scanUser(row pgx.Row) (*User, error) {
	var u User
	if err := row.Scan(
		&u.ID,
		&u.Email,
		&u.Username,
		&u.Role,
		&u.Password,
		&u.Avatar,
		&u.CreatedAt,
		&u.UpdatedAt,
	); err != nil {
		return nil, fmt.Errorf("scan user: %w", err)
	}

	return &u, nil
}
