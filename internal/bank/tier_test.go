package bank_test

import (
	"errors"
	"testing"

	"github.com/evolutionlabs-core/beerus/internal/bank"
	"github.com/evolutionlabs-core/beerus/internal/bank/banktest"
)

func TestTiers(t *testing.T) {
	b := newBank(t, "bank-a", "999001", "901", 0)
	c := mustCustomer(t, b.Bank, "c0", "Ada Obi")
	acc, err := b.OpenAccount(ctx, "a0", c.ID, bank.ProductSavings, bank.DefaultKYCTier, t0)
	chk(t, err)
	n := acc.NUBAN
	message := func(err error) string {
		var m interface{ Message() string }
		switch {
		case err == nil:
			return ""
		case errors.As(err, &m):
			return m.Message()
		}
		return err.Error()
	}
	deposit := func(key string, amount int64) error {
		_, err := b.CashDeposit(ctx, key, n, amount, t0)
		if err != nil {
			return b.CashRefusal(ctx, n, amount, err)
		}
		return nil
	}
	credit := func(seq int, amount int64) (string, error) {
		ans, err := b.Credit(ctx, bank.NIPCredit{SessionID: banktest.Session("999002", seq), FromCode: "999002", FromBankName: "Bank B", FromNUBAN: "9020000011", FromName: "TUNDE BELLO", ToNUBAN: n, Amount: amount, CreatedAt: t0}, t0)
		return ans.Code, err
	}
	steps := []struct {
		name string
		run  func() (string, error)
		want string
	}{
		{"opens at tier 1", func() (string, error) { return "", nil }, ""},
		{"tier 0 refused", func() (string, error) {
			_, err := b.OpenAccount(ctx, "a1", c.ID, bank.ProductCurrent, 0, t0)
			return "", err
		}, "ledger: invalid entry: tier 0 must be 1, 2 or 3"},
		{"tier 4 refused", func() (string, error) { return "", b.ChangeTier(ctx, n, 4) }, "ledger: invalid entry: tier 4 must be 1, 2 or 3"},
		{"deposit below the cap", func() (string, error) { return "", deposit("d1", 25000000) }, ""},
		{"deposit past the cap", func() (string, error) { return "", deposit("d2", 5000001) },
			"Account " + n + " holds ₦250,000.00 and its tier allows ₦300,000.00; deposit ₦50,000.00 or less, or move it to a higher tier."},
		{"deposit up to the cap", func() (string, error) { return "", deposit("d3", 5000000) }, ""},
		{"deposit into a full account", func() (string, error) { return "", deposit("d4", 1) },
			"Account " + n + " holds ₦300,000.00, the most its tier allows; move it to a higher tier first."},
		{"NIP credit past the cap", func() (string, error) { return credit(1, 100) }, "61"},
		{"up to tier 2", func() (string, error) { return "", b.ChangeTier(ctx, n, 2) }, ""},
		{"NIP credit fits tier 2", func() (string, error) { return credit(2, 20000000) }, "00"},
		{"down to tier 1 refused", func() (string, error) { return "", b.ChangeTier(ctx, n, 1) },
			"Account " + n + " holds ₦500,000.00 and tier 1 allows ₦300,000.00; withdraw ₦200,000.00 first or choose a higher tier."},
		{"up to tier 3", func() (string, error) { return "", b.ChangeTier(ctx, n, 3) }, ""},
		{"no cap at tier 3", func() (string, error) { return "", deposit("d5", 1000000000) }, ""},
	}
	for _, s := range steps {
		code, err := s.run()
		if got := code + message(err); got != s.want {
			t.Fatalf("%s: got %q, want %q", s.name, got, s.want)
		}
	}
	got, err := b.L.Account(ctx, bank.CustomerAccount(n))
	chk(t, err)
	bal, err := b.L.Balance(ctx, bank.CustomerAccount(n))
	chk(t, err)
	if got.KYCTier != 3 || bal != 1050000000 {
		t.Fatalf("tier %d, balance %d; want 3, 1050000000", got.KYCTier, bal)
	}
}
