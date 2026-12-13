package wallet

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrTransfer = errors.New("invalid transfer")
	ErrFunds    = errors.New("insufficient funds")
	ErrItem     = errors.New("unknown item")
)

type Repo struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repo {
	return &Repo{db: db}
}

func debit(ctx context.Context, tx pgx.Tx, userID, amount int64) error {
	tag, err := tx.Exec(ctx, `
        UPDATE wallets SET balance = balance - $1
        WHERE user_id = $2 AND balance >= $1`, amount, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrFunds
	}
	return nil
}

func (r *Repo) Transfer(ctx context.Context, from int64, recipient string, amount int64) error {
	if amount <= 0 || recipient == "" {
		return ErrTransfer
	}

	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		// Один и тот же порядок блокировок для A → B и B → A.
		rows, err := tx.Query(ctx, `
            SELECT user_id FROM wallets
            WHERE user_id = $1 OR user_id = (SELECT id FROM users WHERE username = $2)
            ORDER BY user_id FOR UPDATE`, from, recipient)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		if len(ids) != 2 {
			return ErrTransfer
		}
		to := ids[0]
		if to == from {
			to = ids[1]
		}
		if err := debit(ctx, tx, from, amount); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE wallets SET balance = balance + $1 WHERE user_id = $2", amount, to); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO transfers (sender_id, recipient_id, amount) VALUES ($1, $2, $3)", from, to, amount)
		return err
	})
}

func (r *Repo) Buy(ctx context.Context, userID int64, item string) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var price int64
		err := tx.QueryRow(ctx, "SELECT price FROM merch WHERE name = $1", item).Scan(&price)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrItem
		}
		if err != nil {
			return err
		}
		if err := debit(ctx, tx, userID, price); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
            INSERT INTO inventory (user_id, item, quantity) VALUES ($1, $2, 1)
            ON CONFLICT (user_id, item) DO UPDATE SET quantity = inventory.quantity + 1`, userID, item)
		return err
	})
}
