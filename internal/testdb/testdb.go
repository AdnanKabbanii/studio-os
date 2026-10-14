package testdb

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/peterldowns/pgtestdb"
	"github.com/peterldowns/pgtestdb/migrators/goosemigrator"

	"studioos/platform/internal/database"
	"studioos/platform/migrations"
)

const defaultURL = "postgres://studioos:studioos@localhost:54330/studioos?sslmode=disable"

// migrator builds the template database the way production is migrated: our migrations, then River's.
type migrator struct {
	goose *goosemigrator.GooseMigrator
}

func (m migrator) Hash() (string, error) {
	h, err := m.goose.Hash()
	if err != nil {
		return "", err
	}
	v, err := database.RiverVersion()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s-river%d", h, v), nil
}

func (m migrator) Migrate(ctx context.Context, db *sql.DB, conf pgtestdb.Config) error {
	if err := m.goose.Migrate(ctx, db, conf); err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, conf.URL())
	if err != nil {
		return fmt.Errorf("open template database: %w", err)
	}
	defer pool.Close()
	return database.MigrateRiver(ctx, pool, slog.New(slog.DiscardHandler))
}

func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = defaultURL
	}
	base, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatalf("parse DATABASE_URL: %v", err)
	}
	conf := pgtestdb.Config{
		DriverName: "pgx",
		Host:       base.Host,
		Port:       strconv.FormatUint(uint64(base.Port), 10),
		User:       base.User,
		Password:   base.Password,
		Database:   base.Database,
		Options:    "sslmode=disable",
	}
	db := pgtestdb.Custom(t, conf, migrator{goose: goosemigrator.New(".", goosemigrator.WithFS(migrations.FS))})

	pool, err := pgxpool.New(context.Background(), db.URL())
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// Unit inserts a business unit with the given phases, in order, and returns the unit and its phase ids.
func Unit(t *testing.T, pool *pgxpool.Pool, name string, phases ...string) (uuid.UUID, []uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	var unitID uuid.UUID
	if err := pool.QueryRow(ctx, "INSERT INTO units (name) VALUES ($1) RETURNING id", name).Scan(&unitID); err != nil {
		t.Fatalf("insert unit %q: %v", name, err)
	}
	ids := make([]uuid.UUID, len(phases))
	for i, phase := range phases {
		err := pool.QueryRow(ctx,
			"INSERT INTO unit_phases (unit_id, position, name) VALUES ($1, $2, $3) RETURNING id", unitID, int64(i+1), phase,
		).Scan(&ids[i])
		if err != nil {
			t.Fatalf("insert phase %q: %v", phase, err)
		}
	}
	return unitID, ids
}
