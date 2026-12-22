package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"
	"uuid"

	"github.com/jethroTLOU/tokigura/internal/core/database"
)

const (
	defaultSessionTTL      = 30 * 24 * time.Hour
	defaultCleanupInterval = 24 * time.Hour
	refreshTokenBytes      = 32
)

type Config struct {
	TTL             time.Duration
	CleanupInterval time.Duration
}

type Service struct {
	repo *repository
	ttl  time.Duration
}

func NewService(db *database.DB, cfg Config) *Service {
	ttl := cfg.TTL
	if ttl <= 0 {
		ttl = defaultSessionTTL
	}

	return &Service{
		repo: newRepository(db),
		ttl:  ttl,
	}
}

func (s *Service) Create(ctx context.Context, params CreateParams) (*IssuedToken, error) {
	token := generateRefreshToken()
	expiresAt := time.Now().UTC().Add(s.ttl)

	sess := &Session{
		ID:            uuid.NewV7(),
		UserID:        params.UserID,
		TokenHash:     hashToken(token),
		DeviceInfo:    params.UserAgent,
		IPAddress:     params.IP,
		LastIPAddress: params.IP,
		ExpiresAt:     expiresAt,
	}

	if err := s.repo.create(ctx, sess); err != nil {
		return nil, err
	}

	return &IssuedToken{
		Token:     token,
		ExpiresAt: expiresAt,
	}, nil
}

func (s *Service) GetByToken(ctx context.Context, refreshToken string) (*Session, error) {
	return s.repo.getByTokenHash(ctx, hashToken(refreshToken))
}

func (s *Service) GetByTokenForUpdate(ctx context.Context, refreshToken string) (*Session, error) {
	return s.repo.getByTokenHashForUpdate(ctx, hashToken(refreshToken))
}

func (s *Service) Rotate(ctx context.Context, params RotateParams) (*IssuedToken, error) {
	token := generateRefreshToken()
	expiresAt := time.Now().UTC().Add(s.ttl)

	err := s.repo.updateRotated(ctx, updateRotatedParams{
		ID:        params.SessionID,
		OldHash:   params.OldHash,
		NewHash:   hashToken(token),
		IP:        params.IP,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		return nil, err
	}

	return &IssuedToken{
		Token:     token,
		ExpiresAt: expiresAt,
	}, nil
}

func (s *Service) DeleteByToken(ctx context.Context, refreshToken string) error {
	return s.repo.deleteByTokenHash(ctx, hashToken(refreshToken))
}

func (s *Service) DeleteByID(ctx context.Context, id uuid.UUID) error {
	return s.repo.deleteByID(ctx, id)
}

func (s *Service) DeleteAllByUserID(ctx context.Context, userID uuid.UUID) error {
	return s.repo.deleteAllByUserID(ctx, userID)
}

func (s *Service) DeleteExpired(ctx context.Context) error {
	return s.repo.deleteExpired(ctx)
}

func generateRefreshToken() string {
	b := make([]byte, refreshTokenBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
