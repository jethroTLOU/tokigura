package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/jethroTLOU/tokigura/internal/core/domain"
)

const testDBAdvisoryLockKey int64 = 0x746f6b6967757261 // "tokigura"

func TestErrorHelpers(t *testing.T) {
	if !IsNotFound(pgx.ErrNoRows) {
		t.Error("expected pgx.ErrNoRows to match IsNotFound")
	}
	if !IsNotFound(fmt.Errorf("wrapped: %w", sql.ErrNoRows)) {
		t.Error("expected wrapped sql.ErrNoRows to match IsNotFound")
	}
	if IsNotFound(errors.New("other error")) {
		t.Error("expected unrelated error not to match IsNotFound")
	}

	uniqueErr := &pgconn.PgError{Code: pgerrcode.UniqueViolation}
	if !IsUniqueViolation(uniqueErr) {
		t.Error("expected 23505 PgError to match IsUniqueViolation")
	}
	if !IsUniqueViolation(fmt.Errorf("wrapped: %w", uniqueErr)) {
		t.Error("expected wrapped 23505 PgError to match IsUniqueViolation")
	}
	if IsUniqueViolation(&pgconn.PgError{Code: pgerrcode.ForeignKeyViolation}) {
		t.Error("expected 23503 PgError not to match IsUniqueViolation")
	}
	if IsUniqueViolation(errors.New("other error")) {
		t.Error("expected unrelated error not to match IsUniqueViolation")
	}

	undefErr := &pgconn.PgError{Code: pgerrcode.UndefinedObject}
	if !isUndefinedObject(undefErr) {
		t.Error("expected 42704 PgError to match isUndefinedObject")
	}
	if isUndefinedObject(uniqueErr) {
		t.Error("expected 23505 PgError not to match isUndefinedObject")
	}
}

func TestMigrate(t *testing.T) {
	db := openLockedTestDB(t)
	ctx := t.Context()

	// Ensure DB is left migrated up even if an assertion fails mid-test.
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if err := db.Migrate(cleanupCtx); err != nil {
			t.Errorf("restore migrations in cleanup: %v", err)
		}
	})

	// Up must be idempotent.
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("first Migrate: %v", err)
	}
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("second Migrate (idempotency): %v", err)
	}

	assertSchemaObjects(t, db, true)

	// Run goose Down cleanly.
	migrationsFS, err := fs.Sub(embedMigrations, "migrations")
	if err != nil {
		t.Fatalf("sub embedded migrations: %v", err)
	}

	sqldb := stdlib.OpenDBFromPool(db.Pool())
	defer func() {
		if closeErr := sqldb.Close(); closeErr != nil {
			t.Errorf("close migration sqldb: %v", closeErr)
		}
	}()

	provider, err := goose.NewProvider(goose.DialectPostgres, sqldb, migrationsFS)
	if err != nil {
		t.Fatalf("create goose provider: %v", err)
	}

	results, err := provider.DownTo(ctx, 0)
	if err != nil {
		t.Fatalf("goose DownTo(0): %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one migration rolled back by DownTo(0)")
	}

	assertSchemaObjects(t, db, false)

	// Re-apply Up and verify pool Reset re-registers the recreated user_role ENUM OID.
	if err = db.Migrate(ctx); err != nil {
		t.Fatalf("re-apply Migrate after Down: %v", err)
	}

	assertSchemaObjects(t, db, true)

	userID := uuid.NewV7()
	err = insertTestUser(ctx, db, userID, "migrate-check@example.com", "migrate_check", domain.RoleAdmin)
	if err != nil {
		t.Fatalf("insert user after Down->Up migration: %v", err)
	}

	got, err := findTestUser(ctx, db, userID)
	if err != nil {
		t.Fatalf("query user after Down->Up migration: %v", err)
	}
	if got.email != "migrate-check@example.com" || got.username != "migrate_check" || got.role != domain.RoleAdmin {
		t.Fatalf("got %+v, want migrate_check admin", got)
	}

	truncateUsers(t, db)
}

func TestWithTx(t *testing.T) {
	db := openLockedTestDB(t)
	ctx := t.Context()

	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("migrate test database: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if _, err := db.Pool().Exec(cleanupCtx, "TRUNCATE TABLE users CASCADE"); err != nil {
			t.Errorf("truncate users in cleanup: %v", err)
		}
	})

	t.Run("commit persists changes", func(t *testing.T) {
		truncateUsers(t, db)
		subCtx := t.Context()
		userID := uuid.NewV7()

		err := db.WithTx(subCtx, func(txCtx context.Context) error {
			return insertTestUser(txCtx, db, userID, "commit@example.com", "commit_user", domain.RoleUser)
		})
		if err != nil {
			t.Fatalf("WithTx commit: %v", err)
		}

		got, err := findTestUser(subCtx, db, userID)
		if err != nil {
			t.Fatalf("findTestUser after commit: %v", err)
		}
		if got.email != "commit@example.com" || got.username != "commit_user" {
			t.Fatalf("unexpected persisted user: %+v", got)
		}
	})

	t.Run("error rolls back changes", func(t *testing.T) {
		truncateUsers(t, db)
		subCtx := t.Context()
		userID := uuid.NewV7()
		sentinelErr := errors.New("force rollback")

		err := db.WithTx(subCtx, func(txCtx context.Context) error {
			if createErr := insertTestUser(
				txCtx,
				db,
				userID,
				"rollback@example.com",
				"rollback_user",
				domain.RoleUser,
			); createErr != nil {
				return createErr
			}
			return sentinelErr
		})
		if !errors.Is(err, sentinelErr) {
			t.Fatalf("WithTx error = %v, want %v", err, sentinelErr)
		}

		_, err = findTestUser(subCtx, db, userID)
		if !IsNotFound(err) {
			t.Fatalf("findTestUser after rollback err = %v, want IsNotFound", err)
		}
	})

	t.Run("panic rolls back changes", func(t *testing.T) {
		truncateUsers(t, db)
		subCtx := t.Context()
		userID := uuid.NewV7()

		var recovered any
		func() {
			defer func() {
				recovered = recover()
			}()

			if txErr := db.WithTx(subCtx, func(txCtx context.Context) error {
				if createErr := insertTestUser(
					txCtx,
					db,
					userID,
					"panic@example.com",
					"panic_user",
					domain.RoleUser,
				); createErr != nil {
					t.Errorf("insert user before panic: %v", createErr)
					return createErr
				}
				panic("forced tx panic")
			}); txErr != nil {
				t.Errorf("expected panic instead of error: %v", txErr)
			}
		}()

		if recovered != "forced tx panic" {
			t.Fatalf("recovered panic = %v, want %q", recovered, "forced tx panic")
		}

		_, err := findTestUser(subCtx, db, userID)
		if !IsNotFound(err) {
			t.Fatalf("findTestUser after panic rollback err = %v, want IsNotFound", err)
		}
	})

	t.Run("nested savepoint survives unique violation without aborting outer tx", func(t *testing.T) {
		truncateUsers(t, db)
		subCtx := t.Context()
		outerUserID := uuid.NewV7()
		afterUserID := uuid.NewV7()

		err := db.WithTx(subCtx, func(outerCtx context.Context) error {
			if createErr := insertTestUser(
				outerCtx,
				db,
				outerUserID,
				"outer@example.com",
				"outer_user",
				domain.RoleUser,
			); createErr != nil {
				return createErr
			}

			innerErr := db.WithTx(outerCtx, func(innerCtx context.Context) error {
				return insertTestUser(
					innerCtx,
					db,
					uuid.NewV7(),
					"OUTER@example.com",
					"inner_conflict",
					domain.RoleUser,
				)
			})
			if !IsUniqueViolation(innerErr) {
				return fmt.Errorf("expected inner unique violation (23505), got %w", innerErr)
			}

			// Without SAVEPOINT rollback, Postgres aborts outer tx with 25P02 here.
			return insertTestUser(outerCtx, db, afterUserID, "after@example.com", "after_user", domain.RoleUser)
		})
		if err != nil {
			t.Fatalf("outer WithTx failed after inner savepoint rollback: %v", err)
		}

		if _, err = findTestUser(subCtx, db, outerUserID); err != nil {
			t.Fatalf("expected outer user to be committed: %v", err)
		}
		if _, err = findTestUser(subCtx, db, afterUserID); err != nil {
			t.Fatalf("expected post-savepoint user to be committed: %v", err)
		}
	})
}

func insertTestUser(
	ctx context.Context,
	db *DB,
	id uuid.UUID,
	email string,
	username string,
	role domain.Role,
) error {
	_, err := db.Conn(ctx).Exec(
		ctx,
		"INSERT INTO users (id, email, username, role, password) VALUES ($1, $2, $3, $4, $5)",
		id,
		email,
		username,
		role,
		"hashed-password",
	)
	return err
}

type testUser struct {
	email    string
	username string
	role     domain.Role
}

func findTestUser(ctx context.Context, db *DB, id uuid.UUID) (testUser, error) {
	var u testUser
	err := db.Conn(ctx).QueryRow(
		ctx,
		"SELECT email, username, role FROM users WHERE id = $1",
		id,
	).Scan(&u.email, &u.username, &u.role)
	return u, err
}

func openLockedTestDB(t *testing.T) *DB {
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

	db, err := Connect(ctx, Config{DSN: dsn})
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}
	t.Cleanup(db.Close)

	return db
}

func truncateUsers(t *testing.T, db *DB) {
	t.Helper()

	if _, err := db.Pool().Exec(t.Context(), "TRUNCATE TABLE users CASCADE"); err != nil {
		t.Fatalf("truncate users: %v", err)
	}
}

func assertSchemaObjects(t *testing.T, db *DB, wantExists bool) {
	t.Helper()

	ctx := t.Context()
	checks := []struct {
		name  string
		query string
		arg   string
	}{
		{
			name: "table users",
			query: `SELECT EXISTS (
				SELECT 1 FROM pg_class c
				JOIN pg_namespace n ON n.oid = c.relnamespace
				WHERE n.nspname = current_schema() AND c.relname = $1 AND c.relkind = 'r'
			)`,
			arg: "users",
		},
		{
			name: "table user_sessions",
			query: `SELECT EXISTS (
				SELECT 1 FROM pg_class c
				JOIN pg_namespace n ON n.oid = c.relnamespace
				WHERE n.nspname = current_schema() AND c.relname = $1 AND c.relkind = 'r'
			)`,
			arg: "user_sessions",
		},
		{
			name: "enum user_role",
			query: `SELECT EXISTS (
				SELECT 1 FROM pg_type t
				JOIN pg_namespace n ON n.oid = t.typnamespace
				WHERE n.nspname = current_schema() AND t.typname = $1 AND t.typtype = 'e'
			)`,
			arg: "user_role",
		},
		{
			name: "function set_updated_at",
			query: `SELECT EXISTS (
				SELECT 1 FROM pg_proc p
				JOIN pg_namespace n ON n.oid = p.pronamespace
				WHERE n.nspname = current_schema() AND p.proname = $1
			)`,
			arg: "set_updated_at",
		},
		{
			name: "trigger trg_users_updated_at",
			query: `SELECT EXISTS (
				SELECT 1 FROM pg_trigger tg
				JOIN pg_class c ON c.oid = tg.tgrelid
				JOIN pg_namespace n ON n.oid = c.relnamespace
				WHERE n.nspname = current_schema() AND tg.tgname = $1 AND NOT tg.tgisinternal
			)`,
			arg: "trg_users_updated_at",
		},
	}

	for _, tc := range checks {
		var exists bool
		if err := db.Pool().QueryRow(ctx, tc.query, tc.arg).Scan(&exists); err != nil {
			t.Fatalf("check %s existence: %v", tc.name, err)
		}
		if exists != wantExists {
			t.Fatalf("%s exists = %v, want %v", tc.name, exists, wantExists)
		}
	}
}
