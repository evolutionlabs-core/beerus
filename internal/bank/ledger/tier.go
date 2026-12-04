package ledger

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/evolutionlabs-core/beerus/internal/countrypack"
)

func NewLimits(tiers countrypack.KYCTiers) Limits {
	limits := make(Limits, len(tiers.Tiers))
	for _, t := range tiers.Tiers {
		limits[t.Tier] = TierLimit{DailyOutflow: t.DailyOutflow, MaxBalance: t.MaxBalance}
	}
	return limits
}

func (l *Ledger) ChangeTier(ctx context.Context, code string, tier int) error {
	tx, err := l.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin change tier: %w", err)
	}
	defer tx.Rollback(ctx)
	var id int64
	err = tx.QueryRow(ctx, `SELECT id FROM gl_accounts WHERE code = $1 AND customer FOR UPDATE`, code).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUnknownAccount
	}
	if err != nil {
		return fmt.Errorf("lock account: %w", err)
	}
	var balance int64
	if err := tx.QueryRow(ctx, `SELECT ledger FROM balances WHERE account_id = $1 FOR UPDATE`, id).Scan(&balance); err != nil {
		return fmt.Errorf("read balance: %w", err)
	}
	if limit := l.limits[tier]; limit.MaxBalance > 0 && balance > limit.MaxBalance {
		return &BalanceCapError{Cap: limit.MaxBalance, Balance: balance}
	}
	if _, err := tx.Exec(ctx, `UPDATE gl_accounts SET kyc_tier = $2 WHERE id = $1`, id, tier); err != nil {
		return fmt.Errorf("change tier: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit change tier: %w", err)
	}
	return nil
}
