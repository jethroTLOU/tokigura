package jwt

import (
	"crypto/rand"
	"errors"
	"fmt"
	"time"
	"uuid"

	goJwt "github.com/golang-jwt/jwt/v5"

	"github.com/jethroTLOU/tokigura/internal/core/domain"
)

type Config struct {
	Secret         string
	Issuer         string
	AccessTokenTTL time.Duration
}

type TokenPayload struct {
	UserID uuid.UUID
	Role   domain.Role
}

type Service struct {
	secret         []byte
	issuer         string
	accessTokenTTL time.Duration
}

func NewService(cfg Config) (*Service, error) {
	if cfg.Secret == "" {
		return nil, errors.New("jwt secret must not be empty")
	}
	if cfg.AccessTokenTTL <= 0 {
		return nil, errors.New("jwt access token TTL must be positive")
	}
	if cfg.Issuer == "" {
		cfg.Issuer = "tokigura"
	}

	return &Service{
		secret:         []byte(cfg.Secret),
		issuer:         cfg.Issuer,
		accessTokenTTL: cfg.AccessTokenTTL,
	}, nil
}

func (s *Service) GenerateAccessToken(userID uuid.UUID, role domain.Role) (string, error) {
	now := time.Now()
	claims := Claims{
		Issuer:    s.issuer,
		Subject:   userID.String(),
		ID:        rand.Text(),
		IssuedAt:  goJwt.NewNumericDate(now),
		ExpiresAt: goJwt.NewNumericDate(now.Add(s.accessTokenTTL)),
		Role:      role,
	}

	token := goJwt.NewWithClaims(goJwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(s.secret)
	if err != nil {
		return "", fmt.Errorf("sign access token: %w", err)
	}
	return signed, nil
}

func (s *Service) Parse(tokenString string) (*TokenPayload, error) {
	token, err := goJwt.ParseWithClaims(
		tokenString,
		&Claims{},
		func(_ *goJwt.Token) (any, error) {
			return s.secret, nil
		},
		goJwt.WithValidMethods([]string{goJwt.SigningMethodHS256.Alg()}),
		goJwt.WithExpirationRequired(),
		goJwt.WithIssuer(s.issuer),
	)
	if err != nil {
		return nil, fmt.Errorf("parse access token: %w", err)
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token claims")
	}

	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return nil, fmt.Errorf("invalid token subject: %w", err)
	}

	return &TokenPayload{
		UserID: userID,
		Role:   claims.Role,
	}, nil
}
