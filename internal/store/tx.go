package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"studioos/platform/internal/domain"
)

func InTx(ctx context.Context, pool *pgxpool.Pool, fn func(*Queries) error) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return fn(New(tx))
	})
}

// WithTx also hands over the transaction itself, for work that must commit with the write, such as a job.
func WithTx(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx, *Queries) error) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return fn(tx, New(tx))
	})
}

func Classify(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: %w", domain.ErrNotFound, err)
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.Code {
	case pgerrcode.UniqueViolation:
		return fmt.Errorf("%w: %s", domain.ErrConflict, pgErr.ConstraintName)
	case pgerrcode.ForeignKeyViolation:
		return &domain.FieldError{Field: pgErr.ConstraintName, Reason: "references a record that does not exist"}
	case pgerrcode.CheckViolation, pgerrcode.NotNullViolation:
		return &domain.FieldError{Field: pgErr.ConstraintName, Reason: "violates a database rule"}
	}
	return err
}
