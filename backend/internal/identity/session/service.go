package session

import (
	"context"
	"fmt"
	"uuid"

	"github.com/jethroTLOU/tokigura/internal/core/domain"
	"github.com/jethroTLOU/tokigura/internal/core/jwt"
	"github.com/jethroTLOU/tokigura/pkg/cryptoutil"
)

type repository interface {
	Create(ctx context.Context, s *Session) error
	DeleteByTokenHash(ctx context.Context, hash string) error
	UpdateRotated(ctx context.Context, params UpdateRotatedParams) error
	GetByTokenHash(ctx context.Context, hash string) (*Session, error)
	DeleteExpired(ctx context.Context) error
}
type jwtService interface {
	GenerateTokenPair(userID uuid.UUID, role domain.Role) (*jwt.TokenPair, error)
}

type Service struct {
	repository repository
	jwtService jwtService
}

func NewService(repo repository, jwtSvc jwtService) *Service {
	return &Service{
		repository: repo,
		jwtService: jwtSvc,
	}
}

func (s *Service) Create(ctx context.Context, dto CreateSessionDTO) (*jwt.TokenPair, error) {
	tokens, err := s.jwtService.GenerateTokenPair(dto.UserID, dto.Role)
	if err != nil {
		return nil, fmt.Errorf("session.Create(user_id=%s): %w", dto.UserID, err)
	}

	sess := &Session{
		ID:            uuid.NewV7(),
		UserID:        dto.UserID,
		TokenHash:     cryptoutil.SHA256Hex(tokens.RefreshToken),
		DeviceInfo:    dto.UserAgent,
		IPAddress:     dto.IP,
		LastIPAddress: dto.IP,
		ExpiresAt:     tokens.RefreshExpiresAt,
	}

	if err := s.repository.Create(ctx, sess); err != nil {
		return nil, err
	}

	return tokens, nil
}

func (s *Service) GetSessionByToken(ctx context.Context, refreshToken string) (*Session, error) {
	hash := cryptoutil.SHA256Hex(refreshToken)
	return s.repository.GetByTokenHash(ctx, hash)
}

func (s *Service) DeleteByToken(ctx context.Context, refreshToken string) error {
	hash := cryptoutil.SHA256Hex(refreshToken)
	return s.repository.DeleteByTokenHash(ctx, hash)
}

func (s *Service) RotateSession(ctx context.Context, dto RotateSessionDTO) (*jwt.TokenPair, error) {
	tokens, err := s.jwtService.GenerateTokenPair(dto.UserID, dto.Role)
	if err != nil {
		return nil, fmt.Errorf(
			"session.RotateSession(session_id=%s, user_id=%s): %w",
			dto.SessionID, dto.UserID, err,
		)
	}

	newHash := cryptoutil.SHA256Hex(tokens.RefreshToken)

	err = s.repository.UpdateRotated(ctx, UpdateRotatedParams{
		ID:        dto.SessionID,
		OldHash:   dto.OldHash,
		NewHash:   newHash,
		IP:        dto.IP,
		ExpiresAt: tokens.RefreshExpiresAt,
	})
	if err != nil {
		return nil, err
	}

	return tokens, nil
}

func (s *Service) DeleteExpired(ctx context.Context) error {
	return s.repository.DeleteExpired(ctx)
}
