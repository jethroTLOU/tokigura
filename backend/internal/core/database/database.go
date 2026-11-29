package database

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"

	"github.com/pressly/goose/v3"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/sqlitedialect"
	"go.uber.org/fx"
	_ "modernc.org/sqlite" // Register pure-Go sqlite driver for database/sql.
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

type txKey struct{}

type Config struct {
	DSN string
}

type DB struct {
	*bun.DB
}

func New(lc fx.Lifecycle, cfg Config) (*DB, error) {
	sqldb, err := sql.Open("sqlite", cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	sqldb.SetMaxOpenConns(1)
	sqldb.SetMaxIdleConns(1)
	sqldb.SetConnMaxLifetime(0)

	bunDB := bun.NewDB(sqldb, sqlitedialect.New())
	db := &DB{DB: bunDB}

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			if err := sqldb.PingContext(ctx); err != nil {
				_ = bunDB.Close()
				return fmt.Errorf("ping sqlite: %w", err)
			}

			// Ensure critical pragmas are active even when a custom DSN omits them.
			if _, err := sqldb.ExecContext(ctx, "PRAGMA foreign_keys = ON; PRAGMA busy_timeout = 5000;"); err != nil {
				_ = bunDB.Close()
				return fmt.Errorf("configure sqlite pragmas: %w", err)
			}

			if err := runMigrations(ctx, sqldb); err != nil {
				_ = bunDB.Close()
				return fmt.Errorf("run migrations: %w", err)
			}

			slog.InfoContext(ctx, "SQLite database initialized")
			return nil
		},
		OnStop: func(_ context.Context) error {
			slog.Info("Closing SQLite connection...")
			return bunDB.Close()
		},
	})

	return db, nil
}

func (d *DB) Ping(ctx context.Context) error {
	return d.PingContext(ctx)
}

func (d *DB) Conn(ctx context.Context) bun.IDB {
	if tx, ok := ctx.Value(txKey{}).(bun.Tx); ok {
		return tx
	}
	return d.DB
}

func (d *DB) WithTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txKey{}).(bun.Tx); ok {
		return fn(ctx)
	}
	return d.RunInTx(ctx, nil, func(txCtx context.Context, tx bun.Tx) error {
		return fn(context.WithValue(txCtx, txKey{}, tx))
	})
}

func runMigrations(ctx context.Context, sqldb *sql.DB) error {
	migrationsFS, err := fs.Sub(embedMigrations, "migrations")
	if err != nil {
		return err
	}

	provider, err := goose.NewProvider(goose.DialectSQLite3, sqldb, migrationsFS)
	if err != nil {
		return err
	}

	results, err := provider.Up(ctx)
	if err != nil {
		return err
	}

	for _, r := range results {
		slog.InfoContext(ctx, "Applied migration", "version", r.Source.Version, "duration", r.Duration)
	}

	return nil
}
