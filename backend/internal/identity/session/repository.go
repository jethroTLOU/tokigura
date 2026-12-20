package session

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/jethroTLOU/tokigura/internal/core/database"
)

const sessionColumns = `id, user_id, token_hash, device_info, ip_address, last_ip_address, expires_at, created_at`

type repository struct {
	db *database.DB
}

func newRepository(db *database.DB) *repository {
	return &repository{db: db}
}

func (r *repository) create(ctx context.Context, s *Session) error {
	const query = `
		INSERT INTO user_sessions (
			id, user_id, token_hash, device_info, ip_address, last_ip_address, expires_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7)`

	_, err := r.db.Conn(ctx).Exec(
		ctx,
		query,
		s.ID,
		s.UserID,
		s.TokenHash,
		s.DeviceInfo,
		s.IPAddress,
		s.LastIPAddress,
		s.ExpiresAt,
	)
	if err != nil {
		return fmt.Errorf("insert session: %w", err)
	}

	return nil
}

func (r *repository) getByTokenHash(ctx context.Context, hash string) (*Session, error) {
	const query = `SELECT ` + sessionColumns + ` FROM user_sessions WHERE token_hash = $1`

	s, err := scanSession(r.db.Conn(ctx).QueryRow(ctx, query, hash))
	if err != nil {
		if database.IsNotFound(err) {
			return nil, ErrNotFound.Wrap(err)
		}

		return nil, fmt.Errorf("select session by token hash: %w", err)
	}

	return s, nil
}

func (r *repository) getByTokenHashForUpdate(ctx context.Context, hash string) (*Session, error) {
	const query = `SELECT ` + sessionColumns + ` FROM user_sessions WHERE token_hash = $1 FOR UPDATE`

	s, err := scanSession(r.db.Conn(ctx).QueryRow(ctx, query, hash))
	if err != nil {
		if database.IsNotFound(err) {
			return nil, ErrNotFound.Wrap(err)
		}

		return nil, fmt.Errorf("select session by token hash for update: %w", err)
	}

	return s, nil
}

func (r *repository) deleteByTokenHash(ctx context.Context, hash string) error {
	const query = `DELETE FROM user_sessions WHERE token_hash = $1`

	if _, err := r.db.Conn(ctx).Exec(ctx, query, hash); err != nil {
		return fmt.Errorf("delete session by token hash: %w", err)
	}

	return nil
}

func (r *repository) deleteByID(ctx context.Context, id uuid.UUID) error {
	const query = `DELETE FROM user_sessions WHERE id = $1`

	if _, err := r.db.Conn(ctx).Exec(ctx, query, id); err != nil {
		return fmt.Errorf("delete session %s: %w", id, err)
	}

	return nil
}

func (r *repository) deleteAllByUserID(ctx context.Context, userID uuid.UUID) error {
	const query = `DELETE FROM user_sessions WHERE user_id = $1`

	if _, err := r.db.Conn(ctx).Exec(ctx, query, userID); err != nil {
		return fmt.Errorf("delete sessions by user: %w", err)
	}

	return nil
}

func (r *repository) deleteExpired(ctx context.Context) error {
	const query = `DELETE FROM user_sessions WHERE expires_at < $1`

	if _, err := r.db.Conn(ctx).Exec(ctx, query, time.Now().UTC()); err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}

	return nil
}

func (r *repository) updateRotated(ctx context.Context, params updateRotatedParams) error {
	const query = `
		UPDATE user_sessions
		SET token_hash = $1, last_ip_address = $2, expires_at = $3
		WHERE id = $4 AND token_hash = $5`

	tag, err := r.db.Conn(ctx).Exec(
		ctx,
		query,
		params.NewHash,
		params.IP,
		params.ExpiresAt,
		params.ID,
		params.OldHash,
	)
	if err != nil {
		return fmt.Errorf("update rotated session: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

func scanSession(row pgx.Row) (*Session, error) {
	var s Session
	if err := row.Scan(
		&s.ID,
		&s.UserID,
		&s.TokenHash,
		&s.DeviceInfo,
		&s.IPAddress,
		&s.LastIPAddress,
		&s.ExpiresAt,
		&s.CreatedAt,
	); err != nil {
		return nil, fmt.Errorf("scan session: %w", err)
	}

	return &s, nil
}
