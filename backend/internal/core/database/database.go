package database

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"go.uber.org/fx"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

const rollbackTimeout = 5 * time.Second

type txKey struct{}

type Executor interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type Config struct {
	DSN string
}

type DB struct {
	pool *pgxpool.Pool
}

func New(lc fx.Lifecycle, cfg Config) (*DB, error) {
	pool, err := newPool(context.Background(), cfg)
	if err != nil {
		return nil, err
	}

	db := NewForPool(pool)

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			if startErr := db.Ping(ctx); startErr != nil {
				db.Close()
				return startErr
			}

			if startErr := db.Migrate(ctx); startErr != nil {
				db.Close()
				return startErr
			}

			slog.InfoContext(ctx, "PostgreSQL database initialized")
			return nil
		},
		OnStop: func(ctx context.Context) error {
			slog.InfoContext(ctx, "Closing PostgreSQL connection pool")
			db.Close()
			return nil
		},
	})

	return db, nil
}

func Connect(ctx context.Context, cfg Config) (*DB, error) {
	pool, err := newPool(ctx, cfg)
	if err != nil {
		return nil, err
	}

	db := NewForPool(pool)
	if err := db.Ping(ctx); err != nil {
		db.Close()
		return nil, err
	}

	return db, nil
}

func NewForPool(pool *pgxpool.Pool) *DB {
	return &DB{pool: pool}
}

func (d *DB) Pool() *pgxpool.Pool {
	return d.pool
}

func (d *DB) Close() {
	d.pool.Close()
}

func (d *DB) Ping(ctx context.Context) error {
	if err := d.pool.Ping(ctx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}
	return nil
}

func (d *DB) Migrate(ctx context.Context) error {
	if err := runMigrations(ctx, d.pool); err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}
	// Reset pooled connections so AfterConnect registers newly created custom types (e.g. user_role).
	d.pool.Reset()
	return nil
}

func (d *DB) Conn(ctx context.Context) Executor {
	if tx, ok := ctx.Value(txKey{}).(pgx.Tx); ok {
		return tx
	}
	return d.pool
}

func (d *DB) WithTx(ctx context.Context, fn func(ctx context.Context) error) (retErr error) {
	var (
		tx  pgx.Tx
		err error
	)

	if parentTx, ok := ctx.Value(txKey{}).(pgx.Tx); ok {
		tx, err = parentTx.Begin(ctx)
	} else {
		tx, err = d.pool.Begin(ctx)
	}
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}

	committed := false
	defer func() {
		if committed {
			return
		}
		rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
		defer cancel()
		if rbErr := tx.Rollback(rbCtx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			slog.WarnContext(rbCtx, "failed to rollback transaction", "err", rbErr)
			if retErr != nil {
				retErr = errors.Join(retErr, fmt.Errorf("rollback transaction: %w", rbErr))
			}
		}
	}()

	if err := fn(context.WithValue(ctx, txKey{}, tx)); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	committed = true

	return nil
}

func newPool(ctx context.Context, cfg Config) (*pgxpool.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("parse database config: %w", err)
	}

	poolCfg.AfterConnect = registerCustomTypes

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}

	return pool, nil
}

func registerCustomTypes(ctx context.Context, conn *pgx.Conn) error {
	dt, err := conn.LoadType(ctx, "user_role")
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isUndefinedObject(err) {
			return nil
		}

		return fmt.Errorf("load user_role type: %w", err)
	}

	conn.TypeMap().RegisterType(dt)

	return nil
}

func runMigrations(ctx context.Context, pool *pgxpool.Pool) (retErr error) {
	migrationsFS, err := fs.Sub(embedMigrations, "migrations")
	if err != nil {
		return fmt.Errorf("open embedded migrations: %w", err)
	}

	sqldb := stdlib.OpenDBFromPool(pool)
	defer func() {
		if closeErr := sqldb.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("close migration db handle: %w", closeErr))
		}
	}()

	provider, err := goose.NewProvider(goose.DialectPostgres, sqldb, migrationsFS)
	if err != nil {
		return fmt.Errorf("create goose provider: %w", err)
	}

	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}

	for _, r := range results {
		slog.InfoContext(
			ctx,
			"Applied migration",
			"version",
			r.Source.Version,
			"duration",
			r.Duration,
		)
	}

	return nil
}
