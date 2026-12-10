package session

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/jethroTLOU/tokigura/internal/core/database"
)

type Repository struct {
	db *database.DB
}

func NewRepository(db *database.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, s *Session) error {
	if _, err := r.db.Conn(ctx).NewInsert().Model(s).Exec(ctx); err != nil {
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

func (r *Repository) GetByTokenHash(ctx context.Context, hash string) (*Session, error) {
	s := new(Session)
	err := r.db.Conn(ctx).NewSelect().Model(s).Where("token_hash = ?", hash).Scan(ctx)
	if err != nil {
		if database.IsNotFound(err) {
			return nil, ErrNotFound.Wrap(err)
		}
		return nil, fmt.Errorf("select session by token hash: %w", err)
	}
	return s, nil
}

func (r *Repository) DeleteByTokenHash(ctx context.Context, hash string) error {
	_, err := r.db.Conn(ctx).
		NewDelete().
		Model((*Session)(nil)).
		Where("token_hash = ?", hash).
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("delete session by token hash: %w", err)
	}
	return nil
}

func (r *Repository) DeleteByID(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Conn(ctx).
		NewDelete().
		Model((*Session)(nil)).
		Where("id = ?", id).
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("delete session %s: %w", id, err)
	}
	return nil
}

func (r *Repository) DeleteAllByUserID(ctx context.Context, userID uuid.UUID) error {
	_, err := r.db.Conn(ctx).
		NewDelete().
		Model((*Session)(nil)).
		Where("user_id = ?", userID).
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("delete sessions by user: %w", err)
	}
	return nil
}

func (r *Repository) DeleteExpired(ctx context.Context) error {
	_, err := r.db.Conn(ctx).
		NewDelete().
		Model((*Session)(nil)).
		Where("expires_at < ?", time.Now().UTC()).
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}
	return nil
}

func (r *Repository) UpdateRotated(ctx context.Context, params UpdateRotatedParams) error {
	res, err := r.db.Conn(ctx).
		NewUpdate().
		Model((*Session)(nil)).
		Set("token_hash = ?", params.NewHash).
		Set("last_ip_address = ?", params.IP).
		Set("expires_at = ?", params.ExpiresAt).
		Where("id = ? AND token_hash = ?", params.ID, params.OldHash).
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("update rotated session: %w", err)
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("read rotated session rows affected: %w", err)
	}

	if rows == 0 {
		return ErrNotFound
	}

	return nil
}
