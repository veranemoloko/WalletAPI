package model

import "github.com/google/uuid"

type Wallet struct {
	WalletID uuid.UUID `json:"walletId"`
	Balance  int64     `json:"balance"`
}
