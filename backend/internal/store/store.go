// Package store contains the SQL data layer. Each domain has its own file
// with hand-written SQL using pgxpool. We can move to sqlc later without
// breaking callers — the function signatures here mirror what sqlc would emit.
package store

import (
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store bundles the pgx pool used by all domain repositories.
type Store struct {
	DB *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Store { return &Store{DB: db} }
