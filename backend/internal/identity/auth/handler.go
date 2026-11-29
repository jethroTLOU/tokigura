package auth

import (
	"context"
	"log/slog"
	"net/http"
	"net/netip"
	"time"
	"uuid"

	"github.com/jethroTLOU/tokigura/internal/core/apperr"
	"github.com/jethroTLOU/tokigura/internal/identity/user"
	"github.com/jethroTLOU/tokigura/internal/server/middleware"
	"github.com/labstack/echo/v5"
	"go.uber.org/fx"
)

const (
	refreshCookieName     = "refresh_token"
	authRateLimitWindow   = time.Minute
	registerLimitPerMin   = 5
	loginLimitPerMin      = 5
	refreshLimitPerMin    = 15
)

type Config struct {
	SecureCookies bool
}

type service interface {
	Register(ctx context.Context, dto RegisterRequest) error
	Login(ctx context.Context, dto LoginDTO) (*TokenPair, error)
	Me(ctx context.Context, id uuid.UUID) (*user.User, error)
	Refresh(ctx context.Context, refreshToken string, ip netip.Addr) (*TokenPair, error)
	Logout(ctx context.Context, refreshToken string) error
	LogoutAll(ctx context.Context, userID uuid.UUID) error
}

type Handler struct {
	service       service
	secureCookies bool
	authMW        *middleware.AuthMiddleware
	csrfMW        *middleware.CSRFMiddleware
}

type HandlerParams struct {
	fx.In
	Service service
	Config  Config
	AuthMW  *middleware.AuthMiddleware
	CSRFMW  *middleware.CSRFMiddleware
}

func NewHandler(params HandlerParams) *Handler {
	return &Handler{
		service:       params.Service,
		secureCookies: params.Config.SecureCookies,
		authMW:        params.AuthMW,
		csrfMW:        params.CSRFMW,
	}
}

func (h *Handler) Register(api *echo.Group) {
	registerLimiter := middleware.RateLimit(registerLimitPerMin, authRateLimitWindow)
	loginLimiter := middleware.RateLimit(loginLimitPerMin, authRateLimitWindow)
	refreshLimiter := middleware.RateLimit(refreshLimitPerMin, authRateLimitWindow)

	g := api.Group("/auth")

	g.POST("/register", h.register, registerLimiter)
	g.POST("/login", h.login, loginLimiter)
	g.GET("/me", h.getMe, h.authMW.Required)
	g.POST("/refresh", h.refresh, refreshLimiter, h.csrfMW.Protect)
	g.POST("/logout", h.logout, h.csrfMW.Protect)
	g.POST("/logout-all", h.logoutAll, h.authMW.Required)
}

func (h *Handler) register(c *echo.Context) error {
	var req RegisterRequest
	if err := echo.BindBody(c, &req); err != nil {
		return err
	}
	if err := c.Validate(&req); err != nil {
		return err
	}

	if err := h.service.Register(c.Request().Context(), req); err != nil {
		return err
	}

	return c.JSON(http.StatusCreated, MessageResponse{
		Message: "User created successfully",
	})
}

func (h *Handler) login(c *echo.Context) error {
	var req LoginRequest
	if err := echo.BindBody(c, &req); err != nil {
		return err
	}
	if err := c.Validate(&req); err != nil {
		return err
	}

	tokens, err := h.service.Login(c.Request().Context(), LoginDTO{
		Username:  req.Username,
		Password:  req.Password,
		IP:        clientIP(c),
		UserAgent: c.Request().UserAgent(),
	})
	if err != nil {
		return err
	}

	h.setRefreshCookie(c, tokens.RefreshToken, tokens.RefreshExpiresAt)
	return c.JSON(http.StatusOK, TokenResponse{
		AccessToken: tokens.AccessToken,
	})
}

func (h *Handler) getMe(c *echo.Context) error {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		return apperr.New(apperr.CodeInternal, "failed to get user id from context")
	}

	u, err := h.service.Me(c.Request().Context(), userID)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, &MeResponse{
		ID:       u.ID,
		Username: u.Username,
		Role:     u.Role,
		Email:    u.Email,
		Avatar:   u.Avatar,
	})
}

func (h *Handler) refresh(c *echo.Context) error {
	cookie, err := c.Cookie(refreshCookieName)
	if err != nil || cookie.Value == "" {
		return apperr.New(apperr.CodeUnauthorized, "missing refresh token")
	}

	tokens, err := h.service.Refresh(c.Request().Context(), cookie.Value, clientIP(c))
	if err != nil {
		if apperr.IsCode(err, apperr.CodeUnauthorized) {
			h.clearRefreshCookie(c)
		}
		return err
	}

	h.setRefreshCookie(c, tokens.RefreshToken, tokens.RefreshExpiresAt)
	return c.JSON(http.StatusOK, TokenResponse{
		AccessToken: tokens.AccessToken,
	})
}

func (h *Handler) logout(c *echo.Context) error {
	ctx := c.Request().Context()
	if cookie, err := c.Cookie(refreshCookieName); err == nil && cookie.Value != "" {
		if delErr := h.service.Logout(ctx, cookie.Value); delErr != nil {
			slog.WarnContext(ctx, "failed to delete session during logout", "err", delErr)
		}
	}

	h.clearRefreshCookie(c)
	return c.JSON(http.StatusOK, MessageResponse{
		Message: "Successfully logged out",
	})
}

func (h *Handler) logoutAll(c *echo.Context) error {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		return apperr.New(apperr.CodeInternal, "failed to get user id from context")
	}

	if err := h.service.LogoutAll(c.Request().Context(), userID); err != nil {
		return err
	}

	h.clearRefreshCookie(c)
	return c.JSON(http.StatusOK, MessageResponse{
		Message: "Successfully logged out from all sessions",
	})
}

func (h *Handler) setRefreshCookie(c *echo.Context, token string, expires time.Time) {
	c.SetCookie(&http.Cookie{ //nolint:gosec // Secure flag is configured via auth.secureCookies
		Name:     refreshCookieName,
		Value:    token,
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
		Path:     "/api/auth",
		Expires:  expires,
	})
}

func (h *Handler) clearRefreshCookie(c *echo.Context) {
	c.SetCookie(&http.Cookie{ //nolint:gosec // Secure flag is configured via auth.secureCookies
		Name:     refreshCookieName,
		Value:    "",
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
		Path:     "/api/auth",
		Expires:  time.Now().Add(-1 * time.Hour),
		MaxAge:   -1,
	})
}

func clientIP(c *echo.Context) netip.Addr {
	addr, err := netip.ParseAddr(c.RealIP())
	if err != nil {
		return netip.IPv4Unspecified()
	}
	return addr.Unmap()
}
