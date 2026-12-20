package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"time"
	"uuid"

	"golang.org/x/crypto/bcrypt"

	"github.com/jethroTLOU/tokigura/internal/core/database"
	"github.com/jethroTLOU/tokigura/internal/core/domain"
	"github.com/jethroTLOU/tokigura/internal/core/jwt"
	"github.com/jethroTLOU/tokigura/internal/identity/session"
	"github.com/jethroTLOU/tokigura/internal/identity/user"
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

type Service struct {
	users    *user.Service
	sessions *session.Service
	jwt      *jwt.Service
	db       *database.DB
}

func NewService(
	users *user.Service,
	sessions *session.Service,
	jwtSvc *jwt.Service,
	db *database.DB,
) *Service {
	return &Service{
		users:    users,
		sessions: sessions,
		jwt:      jwtSvc,
		db:       db,
	}
}

func (s *Service) Register(ctx context.Context, dto RegisterRequest) error {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(dto.Password), bcryptCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	newUser := &user.User{
		ID:       uuid.NewV7(),
		Email:    dto.Email,
		Username: dto.Username,
		Password: string(hashedPassword),
		Role:     domain.RoleUser,
	}

	if err := s.users.Create(ctx, newUser); err != nil {
		if errors.Is(err, user.ErrAlreadyExists) {
			return err
		}

		return fmt.Errorf("create user %s: %w", newUser.ID, err)
	}

	return nil
}

func (s *Service) Login(ctx context.Context, dto LoginDTO) (*TokenPair, error) {
	u, err := s.users.FindByUsername(ctx, dto.Username)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			//nolint:errcheck // timing-attack guard intentionally discards result
			_ = bcrypt.CompareHashAndPassword(dummyPasswordHash, []byte(dto.Password))

			return nil, ErrInvalidCredentials
		}

		return nil, fmt.Errorf("find user: %w", err)
	}

	if cmpErr := bcrypt.CompareHashAndPassword(
		[]byte(u.Password),
		[]byte(dto.Password),
	); cmpErr != nil {
		return nil, ErrInvalidCredentials
	}

	accessToken, err := s.jwt.GenerateAccessToken(u.ID, u.Role)
	if err != nil {
		return nil, fmt.Errorf("generate access token for user %s: %w", u.ID, err)
	}

	issued, err := s.sessions.Create(ctx, session.CreateParams{
		UserID:    u.ID,
		IP:        dto.IP,
		UserAgent: dto.UserAgent,
	})
	if err != nil {
		return nil, fmt.Errorf("create session for user %s: %w", u.ID, err)
	}

	return &TokenPair{
		AccessToken:      accessToken,
		RefreshToken:     issued.Token,
		RefreshExpiresAt: issued.ExpiresAt,
	}, nil
}

func (s *Service) Me(ctx context.Context, userID uuid.UUID) (*user.User, error) {
	u, err := s.users.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return nil, ErrUserNotFound.Wrap(err)
		}

		return nil, fmt.Errorf("find user %s: %w", userID, err)
	}

	return u, nil
}

func (s *Service) Refresh(
	ctx context.Context,
	refreshToken string,
	ip netip.Addr,
) (*TokenPair, error) {
	var (
		pair           *TokenPair
		staleSessionID uuid.UUID
	)

	err := s.db.WithTx(ctx, func(txCtx context.Context) error {
		var txErr error
		pair, staleSessionID, txErr = s.refreshSessionTx(txCtx, refreshToken, ip)

		return txErr
	})

	if staleSessionID != uuid.Nil() {
		if delErr := s.sessions.DeleteByID(ctx, staleSessionID); delErr != nil {
			slog.WarnContext(ctx, "failed to delete stale session",
				"session_id", staleSessionID,
				"err", delErr,
			)
		}
	}

	if err != nil {
		return nil, fmt.Errorf("refresh session: %w", err)
	}

	return pair, nil
}

func (s *Service) refreshSessionTx(
	txCtx context.Context,
	refreshToken string,
	ip netip.Addr,
) (*TokenPair, uuid.UUID, error) {
	sess, err := s.sessions.GetByTokenForUpdate(txCtx, refreshToken)
	if err != nil {
		if errors.Is(err, session.ErrNotFound) {
			return nil, uuid.Nil(), ErrInvalidSession.Wrap(err)
		}

		return nil, uuid.Nil(), fmt.Errorf("get session: %w", err)
	}

	if sess.ExpiresAt.Before(time.Now().UTC()) {
		return nil, sess.ID, ErrSessionExpired
	}

	u, err := s.users.FindByID(txCtx, sess.UserID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return nil, sess.ID, ErrUserNotFound.Wrap(err)
		}

		return nil, uuid.Nil(), fmt.Errorf("find user %s: %w", sess.UserID, err)
	}

	pair, err := s.issueRotatedPair(txCtx, u, sess, ip)
	if err != nil {
		return nil, uuid.Nil(), err
	}

	return pair, uuid.Nil(), nil
}

func (s *Service) issueRotatedPair(
	ctx context.Context,
	u *user.User,
	sess *session.Session,
	ip netip.Addr,
) (*TokenPair, error) {
	accessToken, err := s.jwt.GenerateAccessToken(u.ID, u.Role)
	if err != nil {
		return nil, fmt.Errorf("generate access token for user %s: %w", u.ID, err)
	}

	issued, err := s.sessions.Rotate(ctx, session.RotateParams{
		SessionID: sess.ID,
		OldHash:   sess.TokenHash,
		IP:        ip,
	})
	if err != nil {
		if errors.Is(err, session.ErrNotFound) {
			return nil, ErrInvalidSession.Wrap(err)
		}

		return nil, fmt.Errorf("rotate session %s: %w", sess.ID, err)
	}

	return &TokenPair{
		AccessToken:      accessToken,
		RefreshToken:     issued.Token,
		RefreshExpiresAt: issued.ExpiresAt,
	}, nil
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	if err := s.sessions.DeleteByToken(ctx, refreshToken); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}

	return nil
}

func (s *Service) LogoutAll(ctx context.Context, userID uuid.UUID) error {
	if err := s.sessions.DeleteAllByUserID(ctx, userID); err != nil {
		return fmt.Errorf("delete user sessions: %w", err)
	}

	return nil
}
