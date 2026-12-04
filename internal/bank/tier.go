package bank

import (
	"context"
	"errors"
	"fmt"

	"github.com/evolutionlabs-core/beerus/internal/bank/ledger"
	"github.com/evolutionlabs-core/beerus/internal/money"
)

func validTier(tier int) bool {
	return tier >= DefaultKYCTier && tier <= MaxKYCTier
}

func tierInvalid(tier int) error {
	return invalid("tier %d must be 1, 2 or 3", tier)
}

func (b *Bank) ChangeTier(ctx context.Context, nuban string, tier int) error {
	if !validTier(tier) {
		return tierInvalid(tier)
	}
	err := b.L.ChangeTier(ctx, CustomerAccount(nuban), tier)
	var capErr *ledger.BalanceCapError
	if errors.As(err, &capErr) {
		return &TierBalanceError{Account: nuban, Tier: tier, Cap: capErr.Cap, Balance: capErr.Balance}
	}
	if err != nil {
		return fmt.Errorf("change tier of %s: %w", nuban, err)
	}
	return nil
}

type TierBalanceError struct {
	Account string
	Tier    int
	Cap     int64
	Balance int64
}

func (e *TierBalanceError) Error() string {
	return ledger.ErrBalanceCap.Error()
}

func (e *TierBalanceError) Unwrap() error {
	return ledger.ErrBalanceCap
}

func (e *TierBalanceError) Message() string {
	return fmt.Sprintf("Account %s holds %s and tier %d allows %s; withdraw %s first or choose a higher tier.", e.Account, money.FormatNaira(e.Balance), e.Tier, money.FormatNaira(e.Cap), money.FormatNaira(e.Balance-e.Cap))
}

type BalanceCapError struct {
	Account string
	Cap     int64
	Balance int64
	Amount  int64
}

func (e *BalanceCapError) Error() string {
	return ledger.ErrBalanceCap.Error()
}

func (e *BalanceCapError) Unwrap() error {
	return ledger.ErrBalanceCap
}

func (e *BalanceCapError) Message() string {
	if e.Balance >= e.Cap {
		return fmt.Sprintf("Account %s holds %s, the most its tier allows; move it to a higher tier first.", e.Account, money.FormatNaira(e.Balance))
	}
	return fmt.Sprintf("Account %s holds %s and its tier allows %s; deposit %s or less, or move it to a higher tier.", e.Account, money.FormatNaira(e.Balance), money.FormatNaira(e.Cap), money.FormatNaira(e.Cap-e.Balance))
}
