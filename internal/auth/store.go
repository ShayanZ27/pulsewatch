package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{
		pool: pool,
	}
}

func (s *Store) InitSchema(ctx context.Context) error {
	query := `CREATE TABLE IF NOT EXISTS users (
		id            SERIAL PRIMARY KEY,
		email         TEXT UNIQUE NOT NULL,
		password_hash TEXT NOT NULL,
		role          TEXT NOT NULL DEFAULT 'user',
		created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);`

	_, err := s.pool.Exec(ctx, query)
	if err != nil {
		return fmt.Errorf("Users InitSchema: %w", err)
	}
	return nil
}

func (s *Store) CreateUser(ctx context.Context, email, passwordHash string) (User, error) {
	query := `INSERT INTO users (email, password_hash)
	VALUES ($1, $2)
	RETURNING id, email, role`

	row := s.pool.QueryRow(ctx, query, email, passwordHash)

	var u User
	err := row.Scan(&u.ID, &u.Email, &u.Role)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return User{}, fmt.Errorf("CreateUser: %w", ErrEmailExists)
	}
	if err != nil {
		return User{}, fmt.Errorf("CreateUser: %w", err)
	}

	return u, nil
}

func (s *Store) FindByEmail(ctx context.Context, email string) (User, error) {
	query := `SELECT id, email, password_hash, role
	FROM users
	WHERE email = $1`

	row := s.pool.QueryRow(ctx, query, email)

	var u User
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role)

	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, fmt.Errorf("FindByEmail: %w", ErrInvalidCredentials)
	}
	if err != nil {
		return User{}, fmt.Errorf("FindByEmail: %w", err)
	}

	return u, nil
}
