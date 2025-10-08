package model

import (
	"time"

	"github.com/google/uuid"
)

type Transaction struct {
	ID            int64     `json:"id"`
	WalletID      uuid.UUID `json:"walletId"`
	OperationType string    `json:"operationType"`
	Amount        int64     `json:"amount"`
	CreatedAt     time.Time `json:"createdAt"`
	Processed     bool      `json:"processed"`
}
