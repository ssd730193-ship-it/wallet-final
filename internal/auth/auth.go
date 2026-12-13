package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInput        = errors.New("invalid request")
	ErrUnauthorized = errors.New("invalid credentials")
)

type Service struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Service {
	return &Service{db: db}
}

func (s *Service) Login(ctx context.Context, name, password string) (string, error) {
	if name == "" || strings.TrimSpace(name) != name || strings.ContainsRune(name, 0) ||
		utf8.RuneCountInString(name) > 64 || password == "" || len(password) > 72 {
		return "", ErrInput
	}

	const find = "SELECT password_hash FROM users WHERE username = $1"
	var hash string
	err := s.db.QueryRow(ctx, find, name).Scan(&hash)
	if errors.Is(err, pgx.ErrNoRows) {
		created, createErr := s.register(ctx, name, password)
		if createErr != nil {
			return "", createErr
		}
		if created {
			return s.issue(ctx, name)
		}
		// Другой запрос успел зарегистрировать это имя. Проверяем его пароль.
		err = s.db.QueryRow(ctx, find, name).Scan(&hash)
	}
	if err != nil {
		return "", err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return "", ErrUnauthorized
	}
	return s.issue(ctx, name)
}

func (s *Service) register(ctx context.Context, name, password string) (bool, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return false, err
	}
	tag, err := s.db.Exec(ctx, `
        WITH created AS (
            INSERT INTO users (username, password_hash) VALUES ($1, $2)
            ON CONFLICT (username) DO NOTHING RETURNING id
        )
        INSERT INTO wallets (user_id) SELECT id FROM created`, name, string(hash))
	return tag.RowsAffected() == 1, err
}

func (s *Service) issue(ctx context.Context, name string) (string, error) {
	token := rand.Text()
	digest := sha256.Sum256([]byte(token))
	_, err := s.db.Exec(ctx, `
        UPDATE users SET token_hash = $1, token_expires_at = now() + interval '24 hours'
        WHERE username = $2`, digest[:], name)
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s *Service) Verify(ctx context.Context, token string) (int64, error) {
	digest := sha256.Sum256([]byte(token))
	var id int64
	err := s.db.QueryRow(ctx, `
        SELECT id FROM users WHERE token_hash = $1 AND token_expires_at > now()`, digest[:]).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrUnauthorized
	}
	return id, err
}
