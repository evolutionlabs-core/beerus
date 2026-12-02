package bank_test

import (
	"errors"
	"testing"

	"github.com/evolutionlabs-core/beerus/internal/bank"
	"github.com/evolutionlabs-core/beerus/internal/bank/ledger"
	"github.com/evolutionlabs-core/beerus/internal/config"
)

func TestBusinessLifecycle(t *testing.T) {
	b := newBank(t, "bank-a", "999001", "901", 0)
	first, second := config.HashKey("first"), config.HashKey("second")
	bz, err := b.AddBusiness(ctx, "k1", "Ada Pay", "", first, t0)
	chk(t, err)
	if bz.Name != "Ada Pay" || bz.Status != bank.BusinessActive || len(bz.PoolNUBAN) != 10 {
		t.Fatalf("added %+v", bz)
	}
	steps := []struct {
		name string
		run  func() error
		want error
		msg  string
	}{
		{"same request again", func() error {
			_, err := b.AddBusiness(ctx, "k1", "Ada Pay", "", second, t0)
			return err
		}, bank.ErrBusinessAdded, "bank: business already added: " + bz.ID + "; run beerus business rekey " + bz.ID + " for a new key"},
		{"same key, other name", func() error {
			_, err := b.AddBusiness(ctx, "k1", "Other", "", second, t0)
			return err
		}, ledger.ErrIdempotency, "add business " + bz.ID + ": " + ledger.ErrIdempotency.Error()},
		{"name enquiry finds the pool", func() error {
			name, err := b.NameEnquiry(ctx, bz.PoolNUBAN)
			if err == nil && name != "Ada Pay" {
				t.Fatalf("name enquiry %q", name)
			}
			return err
		}, nil, ""},
		{"key finds the business", func() error {
			got, err := b.BusinessByKey(ctx, first)
			if err == nil && got.ID != bz.ID {
				t.Fatalf("by key %+v", got)
			}
			return err
		}, nil, ""},
		{"rekey", func() error { return b.RekeyBusiness(ctx, bz.ID, second) }, nil, ""},
		{"old key fails", func() error {
			_, err := b.BusinessByKey(ctx, first)
			return err
		}, bank.ErrUnknownBusiness, bank.ErrUnknownBusiness.Error()},
		{"remove with money in the pool", func() error {
			_, err := b.CashDeposit(ctx, "fund", bz.PoolNUBAN, 1000, t0)
			chk(t, err)
			return b.RemoveBusiness(ctx, bz.ID, t0)
		}, bank.ErrBalanceNotZero, "bank: account balance is not zero: pool account " + bz.PoolNUBAN + " holds ₦10.00; move it out first"},
		{"remove when empty", func() error {
			_, err := b.CashWithdrawal(ctx, "empty", bz.PoolNUBAN, 1000, t0)
			chk(t, err)
			return b.RemoveBusiness(ctx, bz.ID, t0)
		}, nil, ""},
		{"remove again", func() error { return b.RemoveBusiness(ctx, bz.ID, t0) }, nil, ""},
		{"removed key fails", func() error {
			_, err := b.BusinessByKey(ctx, second)
			return err
		}, bank.ErrUnknownBusiness, bank.ErrUnknownBusiness.Error()},
		{"rekey after remove", func() error { return b.RekeyBusiness(ctx, bz.ID, first) }, bank.ErrUnknownBusiness, "bank: unknown business: " + bz.ID},
	}
	for _, s := range steps {
		err := s.run()
		if s.want == nil {
			if err != nil {
				t.Fatalf("%s: %v", s.name, err)
			}
			continue
		}
		if !errors.Is(err, s.want) || err.Error() != s.msg {
			t.Fatalf("%s: got %v, want %q", s.name, err, s.msg)
		}
	}
	list, next, err := b.Businesses(ctx, bank.BusinessRemoved, 10, "")
	chk(t, err)
	if len(list) != 1 || list[0].ID != bz.ID || list[0].RemovedAt == nil || next != "" {
		t.Fatalf("removed list %+v %q", list, next)
	}
}
