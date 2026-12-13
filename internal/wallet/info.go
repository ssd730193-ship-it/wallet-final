package wallet

import "context"

type Item struct {
	Type     string `json:"type"`
	Quantity int64  `json:"quantity"`
}

type Transfer struct {
	From   string `json:"fromUser,omitempty"`
	To     string `json:"toUser,omitempty"`
	Amount int64  `json:"amount"`
}

type Info struct {
	Coins     int64  `json:"coins"`
	Inventory []Item `json:"inventory"`
	History   struct {
		Received []Transfer `json:"received"`
		Sent     []Transfer `json:"sent"`
	} `json:"coinHistory"`
}

// Один запрос даёт общий снимок баланса, инвентаря и истории.
func (r *Repo) Info(ctx context.Context, userID int64) (Info, error) {
	var info Info
	err := r.db.QueryRow(ctx, `
        SELECT balance,
            COALESCE((
                SELECT json_agg(json_build_object('type', item, 'quantity', quantity) ORDER BY item)
                FROM inventory WHERE user_id = $1
            ), '[]'),
            COALESCE((
                SELECT json_agg(json_build_object('fromUser', u.username, 'amount', t.amount) ORDER BY t.id DESC)
                FROM transfers t JOIN users u ON u.id = t.sender_id
                WHERE t.recipient_id = $1
            ), '[]'),
            COALESCE((
                SELECT json_agg(json_build_object('toUser', u.username, 'amount', t.amount) ORDER BY t.id DESC)
                FROM transfers t JOIN users u ON u.id = t.recipient_id
                WHERE t.sender_id = $1
            ), '[]')
        FROM wallets WHERE user_id = $1`, userID).Scan(
		&info.Coins, &info.Inventory, &info.History.Received, &info.History.Sent)
	return info, err
}
