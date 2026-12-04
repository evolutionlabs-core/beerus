package ledger_test

import (
	"context"
	"errors"
	"testing"

	"github.com/evolutionlabs-core/beerus/internal/bank/banktest"
	"github.com/evolutionlabs-core/beerus/internal/bank/ledger"
)

func TestBalanceCaps(t *testing.T) {
	ctx := context.Background()
	l := ledger.New(banktest.Schema(t), ledger.Limits{
		1: {DailyOutflow: 5000000, MaxBalance: 30000000},
		3: {DailyOutflow: 500000000},
	})
	for _, a := range []ledger.Account{
		{Code: "CASH", Name: "Cash", Kind: ledger.Asset},
		{Code: "T1", Name: "Tier one", Kind: ledger.Liability, Customer: true, NUBAN: "0000000011", KYCTier: 1},
		{Code: "T3", Name: "Tier three", Kind: ledger.Liability, Customer: true, NUBAN: "0000000022", KYCTier: 3},
	} {
		_, err := l.OpenAccount(ctx, a)
		chk(t, err)
	}
	for _, c := range []struct {
		name    string
		post    func() error
		wantErr *ledger.BalanceCapError
	}{
		{"credit up to the cap", func() error { return post(l, "t1-to-cap", "T1", 30000000) }, nil},
		{"one kobo over the cap", func() error { return post(l, "t1-over", "T1", 1) }, &ledger.BalanceCapError{Cap: 30000000, Balance: 30000000}},
		{"tier 3 has no cap", func() error { return post(l, "t3-large", "T3", 1<<50) }, nil},
		{"down to a tier the balance is over", func() error { return l.ChangeTier(ctx, "T3", 1) }, &ledger.BalanceCapError{Cap: 30000000, Balance: 1 << 50}},
		{"up to tier 3", func() error { return l.ChangeTier(ctx, "T1", 3) }, nil},
		{"credit after moving up", func() error { return post(l, "t1-after", "T1", 1) }, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := c.post()
			if c.wantErr == nil {
				chk(t, err)
				return
			}
			var got *ledger.BalanceCapError
			if !errors.As(err, &got) || *got != *c.wantErr || !errors.Is(err, ledger.ErrBalanceCap) {
				t.Fatalf("got %v (%+v), want %+v", err, got, c.wantErr)
			}
		})
	}
	if err := l.ChangeTier(ctx, "CASH", 1); !errors.Is(err, ledger.ErrUnknownAccount) {
		t.Fatalf("change tier of a non-customer account: %v", err)
	}
	if b, _ := l.Balance(ctx, "T1"); b != 30000001 {
		t.Fatalf("tier 1 balance %d, want 30000001", b)
	}
	verify(t, l)
}

func post(l *ledger.Ledger, key, account string, amount int64) error {
	_, err := l.Post(context.Background(), e(key, ln("CASH", amount), ln(account, -amount)))
	return err
}
