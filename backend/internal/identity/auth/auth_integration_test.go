package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
	"go.uber.org/fx/fxtest"

	"github.com/jethroTLOU/tokigura/internal/core/database"
	"github.com/jethroTLOU/tokigura/internal/core/jwt"
	"github.com/jethroTLOU/tokigura/internal/identity/auth"
	"github.com/jethroTLOU/tokigura/internal/identity/session"
	"github.com/jethroTLOU/tokigura/internal/identity/user"
	"github.com/jethroTLOU/tokigura/internal/server"
	"github.com/jethroTLOU/tokigura/internal/server/middleware"
)

const (
	testDBAdvisoryLockKey int64 = 0x746f6b6967757261 // "tokigura"
	trustedOrigin               = "http://localhost:5173"
	testJWTSecret               = "auth-integration-test-jwt-secret-32chars"
	testPassword                = "strong-password-123"
)

type apiErrorBody struct {
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	Details   map[string]any `json:"details"`
	RequestID string         `json:"request_id"`
}

func openLockedTestDB(t *testing.T) *database.DB {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}

	ctx := t.Context()

	// Serialize integration tests across packages sharing TEST_DATABASE_URL.
	lockConn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect advisory lock conn: %v", err)
	}
	if _, err = lockConn.Exec(ctx, "SELECT pg_advisory_lock($1)", testDBAdvisoryLockKey); err != nil {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		if closeErr := lockConn.Close(closeCtx); closeErr != nil {
			t.Errorf("close advisory lock conn: %v", closeErr)
		}
		cancel()
		t.Fatalf("acquire test db advisory lock: %v", err)
	}
	t.Cleanup(func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if closeErr := lockConn.Close(closeCtx); closeErr != nil {
			t.Errorf("close advisory lock conn: %v", closeErr)
		}
	})

	db, err := database.Connect(ctx, database.Config{DSN: dsn})
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}
	t.Cleanup(db.Close)

	if err = db.Migrate(ctx); err != nil {
		t.Fatalf("migrate test database: %v", err)
	}

	truncateUsers(t, db)
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if _, truncErr := db.Pool().Exec(cleanupCtx, "TRUNCATE TABLE users CASCADE"); truncErr != nil {
			t.Errorf("truncate users in cleanup: %v", truncErr)
		}
	})

	return db
}

func truncateUsers(t *testing.T, db *database.DB) {
	t.Helper()

	if _, err := db.Pool().Exec(t.Context(), "TRUNCATE TABLE users CASCADE"); err != nil {
		t.Fatalf("truncate users: %v", err)
	}
}

func newTestRouter(t *testing.T, db *database.DB) *echo.Echo {
	t.Helper()

	e, api, err := server.New(server.Params{
		Lifecycle: fxtest.NewLifecycle(t),
		Config: server.Config{
			Addr:         "127.0.0.1:0",
			AllowOrigins: []string{trustedOrigin},
		},
	})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}

	jwtSvc, err := jwt.NewService(jwt.Config{
		Secret:         testJWTSecret,
		Issuer:         "tokigura-test",
		AccessTokenTTL: 15 * time.Minute,
	})
	if err != nil {
		t.Fatalf("jwt.NewService: %v", err)
	}

	csrfMW, err := middleware.NewCSRFMiddleware([]string{trustedOrigin})
	if err != nil {
		t.Fatalf("middleware.NewCSRFMiddleware: %v", err)
	}

	authMW := middleware.NewAuthMiddleware(jwtSvc)
	userSvc := user.NewService(db)
	sessionSvc := session.NewService(db, session.Config{TTL: 24 * time.Hour})
	authSvc := auth.NewService(userSvc, sessionSvc, jwtSvc, db)
	handler := auth.NewHandler(auth.HandlerParams{
		Service: authSvc,
		Config:  auth.Config{SecureCookies: false},
		AuthMW:  authMW,
		CSRFMW:  csrfMW,
	})
	handler.Register(api)

	return e
}

func doJSON(
	t *testing.T,
	e *echo.Echo,
	method string,
	path string,
	payload any,
	customize ...func(*http.Request),
) *httptest.ResponseRecorder {
	t.Helper()

	var body bytes.Buffer
	if payload != nil {
		if err := json.NewEncoder(&body).Encode(payload); err != nil {
			t.Fatalf("encode payload: %v", err)
		}
	}

	req := httptest.NewRequestWithContext(t.Context(), method, path, &body)
	if payload != nil {
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	}
	for _, fn := range customize {
		fn(req)
	}

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func findRefreshCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()

	res := rec.Result()
	defer func() {
		if err := res.Body.Close(); err != nil {
			t.Errorf("close response body: %v", err)
		}
	}()

	for _, c := range res.Cookies() {
		if c.Name == "refresh_token" {
			return c
		}
	}

	t.Fatal(`cookie "refresh_token" not found in Set-Cookie headers`)
	return nil
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) apiErrorBody {
	t.Helper()

	var body apiErrorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal error body %q: %v", rec.Body.String(), err)
	}
	return body
}

func registerUser(t *testing.T, e *echo.Echo, email, username string) {
	t.Helper()

	rec := doJSON(t, e, http.MethodPost, "/api/auth/register", map[string]string{
		"email":    email,
		"username": username,
		"password": testPassword,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("register status = %d, want %d (body: %s)", rec.Code, http.StatusCreated, rec.Body.String())
	}
}

func loginUser(t *testing.T, e *echo.Echo, username string) (string, *http.Cookie) {
	t.Helper()

	rec := doJSON(t, e, http.MethodPost, "/api/auth/login", map[string]string{
		"username": username,
		"password": testPassword,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}

	var tokenResp auth.TokenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &tokenResp); err != nil {
		t.Fatalf("unmarshal token response: %v", err)
	}
	if tokenResp.AccessToken == "" {
		t.Fatal("expected non-empty access_token")
	}

	return tokenResp.AccessToken, findRefreshCookie(t, rec)
}

func withTrustedOrigin(req *http.Request) {
	req.Header.Set(echo.HeaderOrigin, trustedOrigin)
	req.Header.Set("Sec-Fetch-Site", "same-site")
}

func countSessions(t *testing.T, db *database.DB) int {
	t.Helper()

	var count int
	if err := db.Pool().QueryRow(t.Context(), "SELECT COUNT(*) FROM user_sessions").Scan(&count); err != nil {
		t.Fatalf("count user_sessions: %v", err)
	}
	return count
}

func TestAuthFullHTTPFlow(t *testing.T) {
	db := openLockedTestDB(t)
	e := newTestRouter(t, db)

	// 1. Register valid user.
	regRec := doJSON(t, e, http.MethodPost, "/api/auth/register", map[string]string{
		"email":    "alice@example.com",
		"username": "alice_01",
		"password": testPassword,
	})
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register status = %d, want 201 (body: %s)", regRec.Code, regRec.Body.String())
	}
	var regMsg auth.MessageResponse
	if err := json.Unmarshal(regRec.Body.Bytes(), &regMsg); err != nil {
		t.Fatalf("unmarshal register response: %v", err)
	}
	if regMsg.Message != "User created successfully" {
		t.Errorf("register message = %q, want %q", regMsg.Message, "User created successfully")
	}

	// 2. Duplicate email and duplicate username (case-insensitive).
	dupEmailRec := doJSON(t, e, http.MethodPost, "/api/auth/register", map[string]string{
		"email":    "ALICE@EXAMPLE.COM",
		"username": "other_user",
		"password": testPassword,
	})
	if dupEmailRec.Code != http.StatusConflict {
		t.Fatalf("dup email status = %d, want 409", dupEmailRec.Code)
	}
	if body := decodeError(t, dupEmailRec); body.Code != "USER_ALREADY_EXISTS" {
		t.Errorf("dup email code = %q, want USER_ALREADY_EXISTS", body.Code)
	}

	dupUserRec := doJSON(t, e, http.MethodPost, "/api/auth/register", map[string]string{
		"email":    "other@example.com",
		"username": "ALICE_01",
		"password": testPassword,
	})
	if dupUserRec.Code != http.StatusConflict {
		t.Fatalf("dup username status = %d, want 409", dupUserRec.Code)
	}
	if body := decodeError(t, dupUserRec); body.Code != "USER_ALREADY_EXISTS" {
		t.Errorf("dup username code = %q, want USER_ALREADY_EXISTS", body.Code)
	}

	// 3. Login wrong password and unknown user.
	badPassRec := doJSON(t, e, http.MethodPost, "/api/auth/login", map[string]string{
		"username": "alice_01",
		"password": "wrong-password-123",
	})
	if badPassRec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong pass status = %d, want 401", badPassRec.Code)
	}
	if body := decodeError(t, badPassRec); body.Code != "AUTH_INVALID_CREDENTIALS" {
		t.Errorf("wrong pass code = %q, want AUTH_INVALID_CREDENTIALS", body.Code)
	}

	unknownRec := doJSON(t, e, http.MethodPost, "/api/auth/login", map[string]string{
		"username": "nobody",
		"password": testPassword,
	})
	if unknownRec.Code != http.StatusUnauthorized {
		t.Fatalf("unknown user status = %d, want 401", unknownRec.Code)
	}
	if body := decodeError(t, unknownRec); body.Code != "AUTH_INVALID_CREDENTIALS" {
		t.Errorf("unknown user code = %q, want AUTH_INVALID_CREDENTIALS", body.Code)
	}

	// 4. Login valid (uppercase username normalized).
	accessToken, refreshCookie := loginUser(t, e, "ALICE_01")
	if !refreshCookie.HttpOnly {
		t.Error("expected refresh_token cookie to be HttpOnly")
	}
	if refreshCookie.Path != "/api/auth" {
		t.Errorf("refresh_token Path = %q, want /api/auth", refreshCookie.Path)
	}
	if refreshCookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("refresh_token SameSite = %v, want Lax", refreshCookie.SameSite)
	}

	// 5. GET /api/auth/me without Bearer -> 401; with Bearer -> 200.
	noAuthMeRec := doJSON(t, e, http.MethodGet, "/api/auth/me", nil)
	if noAuthMeRec.Code != http.StatusUnauthorized {
		t.Fatalf("me without token status = %d, want 401", noAuthMeRec.Code)
	}

	meRec := doJSON(t, e, http.MethodGet, "/api/auth/me", nil, func(req *http.Request) {
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+accessToken)
	})
	if meRec.Code != http.StatusOK {
		t.Fatalf("me status = %d, want 200 (body: %s)", meRec.Code, meRec.Body.String())
	}
	if !strings.Contains(meRec.Body.String(), `"avatar":null`) {
		t.Errorf("expected raw JSON to contain %q, got %s", `"avatar":null`, meRec.Body.String())
	}

	var meResp auth.MeResponse
	if err := json.Unmarshal(meRec.Body.Bytes(), &meResp); err != nil {
		t.Fatalf("unmarshal me response: %v", err)
	}
	if meResp.ID == uuid.Nil() {
		t.Error("expected non-nil user ID")
	}
	if meResp.Username != "alice_01" || meResp.Email != "alice@example.com" || meResp.Role != "user" {
		t.Errorf("unexpected me response: %+v", meResp)
	}

	// 6. Refresh without cookie -> 401 AUTH_MISSING_REFRESH_TOKEN.
	missingCookieRec := doJSON(t, e, http.MethodPost, "/api/auth/refresh", nil, withTrustedOrigin)
	if missingCookieRec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh without cookie status = %d, want 401", missingCookieRec.Code)
	}
	if body := decodeError(t, missingCookieRec); body.Code != "AUTH_MISSING_REFRESH_TOKEN" {
		t.Errorf("refresh without cookie code = %q, want AUTH_MISSING_REFRESH_TOKEN", body.Code)
	}

	// 7. Refresh with untrusted cross-site origin -> 403 CSRF_REJECTED.
	csrfRec := doJSON(t, e, http.MethodPost, "/api/auth/refresh", nil, func(req *http.Request) {
		req.AddCookie(refreshCookie)
		req.Header.Set(echo.HeaderOrigin, "https://evil.example")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
	})
	if csrfRec.Code != http.StatusForbidden {
		t.Fatalf("csrf refresh status = %d, want 403", csrfRec.Code)
	}
	if body := decodeError(t, csrfRec); body.Code != "CSRF_REJECTED" {
		t.Errorf("csrf refresh code = %q, want CSRF_REJECTED", body.Code)
	}

	// 8. Refresh with valid cookie + trusted origin -> 200 and rotated cookie.
	refreshRec := doJSON(t, e, http.MethodPost, "/api/auth/refresh", nil, func(req *http.Request) {
		req.AddCookie(refreshCookie)
		withTrustedOrigin(req)
	})
	if refreshRec.Code != http.StatusOK {
		t.Fatalf("refresh status = %d, want 200 (body: %s)", refreshRec.Code, refreshRec.Body.String())
	}
	var refreshedTokens auth.TokenResponse
	if err := json.Unmarshal(refreshRec.Body.Bytes(), &refreshedTokens); err != nil {
		t.Fatalf("unmarshal refresh response: %v", err)
	}
	if refreshedTokens.AccessToken == "" {
		t.Fatal("expected non-empty rotated access_token")
	}
	rotatedCookie := findRefreshCookie(t, refreshRec)
	if rotatedCookie.Value == "" || rotatedCookie.Value == refreshCookie.Value {
		t.Fatal("expected refresh_token cookie to be rotated")
	}

	// 9. Replaying old refresh token -> 401 AUTH_INVALID_SESSION and cookie cleared.
	replayRec := doJSON(t, e, http.MethodPost, "/api/auth/refresh", nil, func(req *http.Request) {
		req.AddCookie(refreshCookie)
		withTrustedOrigin(req)
	})
	if replayRec.Code != http.StatusUnauthorized {
		t.Fatalf("replay status = %d, want 401", replayRec.Code)
	}
	if body := decodeError(t, replayRec); body.Code != "AUTH_INVALID_SESSION" {
		t.Errorf("replay code = %q, want AUTH_INVALID_SESSION", body.Code)
	}
	if cleared := findRefreshCookie(t, replayRec); cleared.MaxAge >= 0 {
		t.Errorf("expected replay to clear cookie (MaxAge < 0), got %d", cleared.MaxAge)
	}

	// 10. Logout with rotated cookie clears cookie and invalidates session.
	logoutRec := doJSON(t, e, http.MethodPost, "/api/auth/logout", nil, func(req *http.Request) {
		req.AddCookie(rotatedCookie)
		withTrustedOrigin(req)
	})
	if logoutRec.Code != http.StatusOK {
		t.Fatalf("logout status = %d, want 200 (body: %s)", logoutRec.Code, logoutRec.Body.String())
	}
	if cleared := findRefreshCookie(t, logoutRec); cleared.MaxAge >= 0 {
		t.Errorf("expected logout to clear cookie (MaxAge < 0), got %d", cleared.MaxAge)
	}

	afterLogoutRec := doJSON(t, e, http.MethodPost, "/api/auth/refresh", nil, func(req *http.Request) {
		req.AddCookie(rotatedCookie)
		withTrustedOrigin(req)
	})
	if afterLogoutRec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh after logout status = %d, want 401", afterLogoutRec.Code)
	}
}

func TestAuthValidation(t *testing.T) {
	db := openLockedTestDB(t)

	tests := []struct {
		name      string
		path      string
		payload   map[string]string
		wantField string
	}{
		{
			name:      "register bad email",
			path:      "/api/auth/register",
			payload:   map[string]string{"email": "not-an-email", "username": "valid_user", "password": testPassword},
			wantField: "email",
		},
		{
			name:      "register short username",
			path:      "/api/auth/register",
			payload:   map[string]string{"email": "a@example.com", "username": "ab", "password": testPassword},
			wantField: "username",
		},
		{
			name:      "register invalid username char",
			path:      "/api/auth/register",
			payload:   map[string]string{"email": "a@example.com", "username": "bad@name", "password": testPassword},
			wantField: "username",
		},
		{
			name:      "register short password",
			path:      "/api/auth/register",
			payload:   map[string]string{"email": "a@example.com", "username": "valid_user", "password": "short"},
			wantField: "password",
		},
		{
			name:      "register password exceeds 72 bytes",
			path:      "/api/auth/register",
			payload:   map[string]string{"email": "a@example.com", "username": "valid_user", "password": strings.Repeat("a", 73)},
			wantField: "password",
		},
		{
			name:      "login empty username",
			path:      "/api/auth/login",
			payload:   map[string]string{"username": "", "password": testPassword},
			wantField: "username",
		},
		{
			name:      "login empty password",
			path:      "/api/auth/login",
			payload:   map[string]string{"username": "valid_user", "password": ""},
			wantField: "password",
		},
		{
			name:      "login username exceeds 32 chars",
			path:      "/api/auth/login",
			payload:   map[string]string{"username": strings.Repeat("a", 33), "password": testPassword},
			wantField: "username",
		},
		{
			name:      "login password exceeds 72 bytes",
			path:      "/api/auth/login",
			payload:   map[string]string{"username": "valid_user", "password": strings.Repeat("a", 73)},
			wantField: "password",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestRouter(t, db)
			rec := doJSON(t, e, http.MethodPost, tc.path, tc.payload)
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422 (body: %s)", rec.Code, rec.Body.String())
			}

			body := decodeError(t, rec)
			if body.Code != "VALIDATION_FAILED" {
				t.Errorf("code = %q, want VALIDATION_FAILED", body.Code)
			}
			if _, ok := body.Details[tc.wantField]; !ok {
				t.Errorf("details = %v, want key %q", body.Details, tc.wantField)
			}
		})
	}
}

func TestAuthRefreshExpiredSessionCleanup(t *testing.T) {
	db := openLockedTestDB(t)
	e := newTestRouter(t, db)

	registerUser(t, e, "expired@example.com", "expired_user")
	_, refreshCookie := loginUser(t, e, "expired_user")

	if _, err := db.Pool().Exec(
		t.Context(),
		"UPDATE user_sessions SET expires_at = NOW() - INTERVAL '1 hour'",
	); err != nil {
		t.Fatalf("expire session: %v", err)
	}

	rec := doJSON(t, e, http.MethodPost, "/api/auth/refresh", nil, func(req *http.Request) {
		req.AddCookie(refreshCookie)
		withTrustedOrigin(req)
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body: %s)", rec.Code, rec.Body.String())
	}
	if body := decodeError(t, rec); body.Code != "AUTH_SESSION_EXPIRED" {
		t.Errorf("code = %q, want AUTH_SESSION_EXPIRED", body.Code)
	}
	if cleared := findRefreshCookie(t, rec); cleared.MaxAge >= 0 {
		t.Errorf("expected expired refresh to clear cookie (MaxAge < 0), got %d", cleared.MaxAge)
	}

	if got := countSessions(t, db); got != 0 {
		t.Errorf("user_sessions count = %d, want 0 after stale session cleanup", got)
	}
}

func TestAuthMeDeletedUserReturns401(t *testing.T) {
	db := openLockedTestDB(t)
	e := newTestRouter(t, db)

	registerUser(t, e, "deleted@example.com", "deleted_user")
	accessToken, _ := loginUser(t, e, "deleted_user")

	if _, err := db.Pool().Exec(t.Context(), "DELETE FROM users"); err != nil {
		t.Fatalf("delete users: %v", err)
	}

	rec := doJSON(t, e, http.MethodGet, "/api/auth/me", nil, func(req *http.Request) {
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+accessToken)
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body: %s)", rec.Code, rec.Body.String())
	}
	if body := decodeError(t, rec); body.Code != "AUTH_USER_NOT_FOUND" {
		t.Errorf("code = %q, want AUTH_USER_NOT_FOUND", body.Code)
	}
}

func TestAuthLogoutAll(t *testing.T) {
	db := openLockedTestDB(t)
	e := newTestRouter(t, db)

	registerUser(t, e, "multi@example.com", "multi_user")
	accessToken1, cookie1 := loginUser(t, e, "multi_user")
	_, cookie2 := loginUser(t, e, "multi_user")

	if got := countSessions(t, db); got != 2 {
		t.Fatalf("user_sessions count = %d, want 2", got)
	}

	rec := doJSON(t, e, http.MethodPost, "/api/auth/logout-all", nil, func(req *http.Request) {
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+accessToken1)
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("logout-all status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	if cleared := findRefreshCookie(t, rec); cleared.MaxAge >= 0 {
		t.Errorf("expected logout-all to clear cookie (MaxAge < 0), got %d", cleared.MaxAge)
	}

	if got := countSessions(t, db); got != 0 {
		t.Errorf("user_sessions count = %d, want 0", got)
	}

	for i, c := range []*http.Cookie{cookie1, cookie2} {
		refreshRec := doJSON(t, e, http.MethodPost, "/api/auth/refresh", nil, func(req *http.Request) {
			req.AddCookie(c)
			withTrustedOrigin(req)
		})
		if refreshRec.Code != http.StatusUnauthorized {
			t.Errorf("cookie %d refresh status = %d, want 401", i+1, refreshRec.Code)
		}
	}
}

func TestAuthConcurrentRefresh(t *testing.T) {
	db := openLockedTestDB(t)
	e := newTestRouter(t, db)

	registerUser(t, e, "race@example.com", "race_user")
	_, refreshCookie := loginUser(t, e, "race_user")

	const workers = 5
	statuses := make([]int, workers)
	var wg sync.WaitGroup
	wg.Add(workers)

	for i := range workers {
		go func(idx int) {
			defer wg.Done()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/auth/refresh", nil)
			req.AddCookie(refreshCookie)
			withTrustedOrigin(req)

			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			statuses[idx] = rec.Code
		}(i)
	}
	wg.Wait()

	var okCount, unauthCount int
	for _, code := range statuses {
		switch code {
		case http.StatusOK:
			okCount++
		case http.StatusUnauthorized:
			unauthCount++
		default:
			t.Errorf("unexpected status code %d in concurrent refresh (all: %v)", code, statuses)
		}
	}

	if okCount != 1 || unauthCount != workers-1 {
		t.Fatalf("statuses = %v, want 1x200 and %dx401", statuses, workers-1)
	}
}
