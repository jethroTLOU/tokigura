package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"time"
	"uuid"

	"github.com/jethroTLOU/tokigura/internal/core/apperr"
	"github.com/jethroTLOU/tokigura/internal/core/domain"
	"github.com/jethroTLOU/tokigura/internal/core/jwt"
	"github.com/jethroTLOU/tokigura/internal/identity/session"
	"github.com/jethroTLOU/tokigura/internal/identity/user"
	"golang.org/x/crypto/bcrypt"
)

type userService interface {
	Create(ctx context.Context, u *user.User) error
	FindByUsername(ctx context.Context, username string) (*user.User, error)
	FindByID(ctx context.Context, id uuid.UUID) (*user.User, error)
}

type sessions interface {
	Create(ctx context.Context, dto session.CreateSessionDTO) (*jwt.TokenPair, error)
	GetSessionByToken(ctx context.Context, refreshToken string) (*session.Session, error)
	DeleteByToken(ctx context.Context, refreshToken string) error
	RotateSession(ctx context.Context, dto session.RotateSessionDTO) (*jwt.TokenPair, error)
}

type Service struct {
	users    userService
	sessions sessions
}

func NewService(users userService, sessions sessions) *Service {
	return &Service{
		users:    users,
		sessions: sessions,
	}
}

func (s *Service) Register(ctx context.Context, dto RegisterRequest) error {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(dto.Password), 12)
	if err != nil {
		return fmt.Errorf(
			"auth.Register(username=%s): %w",
			dto.Username,
			apperr.Wrap(err, apperr.CodeInternal, "failed to hash password"),
		)
	}

	newUser := &user.User{
		ID:       uuid.NewV7(),
		Email:    dto.Email,
		Username: dto.Username,
		Password: string(hashedPassword),
		Role:     domain.RoleUser,
	}

	if err := s.users.Create(ctx, newUser); err != nil {
		return fmt.Errorf("auth.Register(username=%s): %w", dto.Username, err)
	}

	return nil
}

func (s *Service) Login(ctx context.Context, dto LoginDTO) (*jwt.TokenPair, error) {
	u, err := s.users.FindByUsername(ctx, dto.Username)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return nil, fmt.Errorf(
				"auth.Login(username=%s, ip=%s): %w",
				dto.Username, dto.IP, ErrInvalidCredentials,
			)
		}
		return nil, fmt.Errorf("auth.Login(ip=%s): %w", dto.IP, err)
	}

	if err = bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(dto.Password)); err != nil {
		return nil, fmt.Errorf(
			"auth.Login(user_id=%s, ip=%s): %w",
			u.ID, dto.IP, ErrInvalidCredentials,
		)
	}

	sessionDTO := session.CreateSessionDTO{
		UserID:    u.ID,
		Role:      u.Role,
		IP:        dto.IP,
		UserAgent: dto.UserAgent,
	}

	pair, err := s.sessions.Create(ctx, sessionDTO)
	if err != nil {
		return nil, fmt.Errorf("auth.Login(ip=%s): %w", dto.IP, err)
	}

	return pair, nil
}

func (s *Service) Me(ctx context.Context, userID uuid.UUID) (*user.User, error) {
	return s.users.FindByID(ctx, userID)
}

func (s *Service) Refresh(
	ctx context.Context,
	refreshToken string,
	ip netip.Addr,
) (*jwt.TokenPair, error) {
	sess, err := s.sessions.GetSessionByToken(ctx, refreshToken)
	if err != nil {
		return nil, fmt.Errorf("auth.Refresh(ip=%s): %w", ip, err)
	}

	if sess.ExpiresAt.Before(time.Now()) {
		if delErr := s.sessions.DeleteByToken(ctx, refreshToken); delErr != nil {
			slog.WarnContext(ctx, "failed to delete expired session",
				"session_id", sess.ID,
				"user_id", sess.UserID,
				"err", delErr,
			)
		}
		return nil, fmt.Errorf(
			"auth.Refresh(ip=%s, session_id=%s, user_id=%s): %w",
			ip, sess.ID, sess.UserID, ErrSessionExpired,
		)
	}

	u, err := s.users.FindByID(ctx, sess.UserID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return nil, fmt.Errorf(
				"auth.Refresh(ip=%s, session_id=%s, user_id=%s): %w",
				ip, sess.ID, sess.UserID, ErrUserNotFound,
			)
		}
		return nil, fmt.Errorf("auth.Refresh(ip=%s, session_id=%s): %w", ip, sess.ID, err)
	}

	pair, err := s.sessions.RotateSession(ctx, session.RotateSessionDTO{
		SessionID: sess.ID,
		UserID:    u.ID,
		Role:      u.Role,
		IP:        ip,
		OldHash:   sess.TokenHash,
	})
	if err != nil {
		return nil, fmt.Errorf(
			"auth.Refresh(ip=%s, session_id=%s, user_id=%s): %w",
			ip, sess.ID, sess.UserID, err,
		)
	}

	return pair, nil
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	if err := s.sessions.DeleteByToken(ctx, refreshToken); err != nil {
		return fmt.Errorf("auth.Logout: %w", err)
	}
	return nil
}
