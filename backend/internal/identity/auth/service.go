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
	"github.com/jethroTLOU/tokigura/internal/identity/session"
	"github.com/jethroTLOU/tokigura/internal/identity/user"
	"golang.org/x/crypto/bcrypt"
)

const bcryptCost = 12

// dummyPasswordHash prevents timing-based username enumeration on login.
var dummyPasswordHash = func() []byte {
	h, err := bcrypt.GenerateFromPassword([]byte("dummy-timing-guard-password"), bcryptCost)
	if err != nil {
		panic(fmt.Errorf("init dummy bcrypt hash: %w", err))
	}
	return h
}()

type userService interface {
	Create(ctx context.Context, u *user.User) error
	FindByUsername(ctx context.Context, username string) (*user.User, error)
	FindByID(ctx context.Context, id uuid.UUID) (*user.User, error)
}

type sessionService interface {
	Create(ctx context.Context, params session.CreateParams) (*session.IssuedToken, error)
	GetByToken(ctx context.Context, refreshToken string) (*session.Session, error)
	Rotate(ctx context.Context, params session.RotateParams) (*session.IssuedToken, error)
	DeleteByToken(ctx context.Context, refreshToken string) error
	DeleteByID(ctx context.Context, id uuid.UUID) error
	DeleteAllByUserID(ctx context.Context, userID uuid.UUID) error
}

type jwtService interface {
	GenerateAccessToken(userID uuid.UUID, role domain.Role) (string, error)
}

type txRunner interface {
	WithTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type Service struct {
	users    userService
	sessions sessionService
	jwt      jwtService
	tx       txRunner
}

func NewService(users userService, sessions sessionService, jwt jwtService, tx txRunner) *Service {
	return &Service{
		users:    users,
		sessions: sessions,
		jwt:      jwt,
		tx:       tx,
	}
}

func (s *Service) Register(ctx context.Context, dto RegisterRequest) error {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(dto.Password), bcryptCost)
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

func (s *Service) Login(ctx context.Context, dto LoginDTO) (*TokenPair, error) {
	u, err := s.users.FindByUsername(ctx, dto.Username)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			_ = bcrypt.CompareHashAndPassword(dummyPasswordHash, []byte(dto.Password))
			return nil, fmt.Errorf(
				"auth.Login(username=%s, ip=%s): %w",
				dto.Username, dto.IP, ErrInvalidCredentials,
			)
		}
		return nil, fmt.Errorf("auth.Login(ip=%s): %w", dto.IP, err)
	}

	if cmpErr := bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(dto.Password)); cmpErr != nil {
		return nil, fmt.Errorf(
			"auth.Login(user_id=%s, ip=%s): %w",
			u.ID, dto.IP, ErrInvalidCredentials,
		)
	}

	accessToken, err := s.jwt.GenerateAccessToken(u.ID, u.Role)
	if err != nil {
		return nil, fmt.Errorf("auth.Login(user_id=%s, ip=%s): %w", u.ID, dto.IP, err)
	}

	issued, err := s.sessions.Create(ctx, session.CreateParams{
		UserID:    u.ID,
		IP:        dto.IP,
		UserAgent: dto.UserAgent,
	})
	if err != nil {
		return nil, fmt.Errorf("auth.Login(user_id=%s, ip=%s): %w", u.ID, dto.IP, err)
	}

	return &TokenPair{
		AccessToken:      accessToken,
		RefreshToken:     issued.Token,
		RefreshExpiresAt: issued.ExpiresAt,
	}, nil
}

func (s *Service) Me(ctx context.Context, userID uuid.UUID) (*user.User, error) {
	return s.users.FindByID(ctx, userID)
}

func (s *Service) Refresh(
	ctx context.Context,
	refreshToken string,
	ip netip.Addr,
) (*TokenPair, error) {
	var pair *TokenPair

	err := s.tx.WithTx(ctx, func(txCtx context.Context) error {
		sess, err := s.sessions.GetByToken(txCtx, refreshToken)
		if err != nil {
			return fmt.Errorf("auth.Refresh(ip=%s): %w", ip, err)
		}

		if sess.ExpiresAt.Before(time.Now().UTC()) {
			if delErr := s.sessions.DeleteByID(txCtx, sess.ID); delErr != nil {
				slog.WarnContext(txCtx, "failed to delete expired session",
					"session_id", sess.ID,
					"user_id", sess.UserID,
					"err", delErr,
				)
			}
			return fmt.Errorf(
				"auth.Refresh(ip=%s, session_id=%s, user_id=%s): %w",
				ip, sess.ID, sess.UserID, ErrSessionExpired,
			)
		}

		u, err := s.users.FindByID(txCtx, sess.UserID)
		if err != nil {
			if errors.Is(err, user.ErrNotFound) {
				_ = s.sessions.DeleteByID(txCtx, sess.ID)
				return fmt.Errorf(
					"auth.Refresh(ip=%s, session_id=%s, user_id=%s): %w",
					ip, sess.ID, sess.UserID, ErrUserNotFound,
				)
			}
			return fmt.Errorf("auth.Refresh(ip=%s, session_id=%s): %w", ip, sess.ID, err)
		}

		accessToken, err := s.jwt.GenerateAccessToken(u.ID, u.Role)
		if err != nil {
			return fmt.Errorf("auth.Refresh(ip=%s, session_id=%s, user_id=%s): %w", ip, sess.ID, u.ID, err)
		}

		issued, err := s.sessions.Rotate(txCtx, session.RotateParams{
			SessionID: sess.ID,
			OldHash:   sess.TokenHash,
			IP:        ip,
		})
		if err != nil {
			return fmt.Errorf(
				"auth.Refresh(ip=%s, session_id=%s, user_id=%s): %w",
				ip, sess.ID, sess.UserID, err,
			)
		}

		pair = &TokenPair{
			AccessToken:      accessToken,
			RefreshToken:     issued.Token,
			RefreshExpiresAt: issued.ExpiresAt,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return pair, nil
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	if err := s.sessions.DeleteByToken(ctx, refreshToken); err != nil {
		return fmt.Errorf("auth.Logout: %w", err)
	}
	return nil
}

func (s *Service) LogoutAll(ctx context.Context, userID uuid.UUID) error {
	if err := s.sessions.DeleteAllByUserID(ctx, userID); err != nil {
		return fmt.Errorf("auth.LogoutAll(user_id=%s): %w", userID, err)
	}
	return nil
}
