-- +goose Up
CREATE MATERIALIZED VIEW wallet_current_balance AS
SELECT 
    w.wallet_id,
    w.balance + COALESCE(SUM(t.amount), 0) as current_balance
FROM wallets w
LEFT JOIN wallet_transactions t ON 
    t.wallet_id = w.wallet_id AND t.processed = false
GROUP BY w.wallet_id, w.balance;

CREATE UNIQUE INDEX idx_wallet_balance_id 
ON wallet_current_balance (wallet_id);

-- +goose Down
DROP INDEX IF EXISTS idx_wallet_balance_id;
DROP MATERIALIZED VIEW IF EXISTS wallet_current_balance;