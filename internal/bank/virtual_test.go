package bank_test

import (
	"errors"
	"testing"

	"github.com/evolutionlabs-core/beerus/internal/bank"
	"github.com/evolutionlabs-core/beerus/internal/bank/banktest"
	"github.com/evolutionlabs-core/beerus/internal/bank/ledger"
	"github.com/evolutionlabs-core/beerus/internal/config"
	"github.com/evolutionlabs-core/beerus/internal/nip"
)

func TestVirtualAccounts(t *testing.T) {
	b := newBank(t, "bank-a", "999001", "901", 0)
	bz, err := b.AddBusiness(ctx, "biz", "APP NAME", config.HashKey("key"), t0)
	chk(t, err)
	va, err := b.AddVirtualAccount(ctx, bz.ID, "ada-1", "ADA OBI", t0)
	chk(t, err)
	if va.AccountName != "APP NAME/ADA OBI" || va.Status != "active" || len(va.AccountNumber) != 10 || va.AccountNumber == bz.PoolNUBAN {
		t.Fatalf("added %+v", va)
	}
	credit := func(n int) (string, error) {
		ans, err := b.Credit(ctx, bank.NIPCredit{SessionID: banktest.Session("999002", n), FromCode: "999002", FromBankName: "Bank B", FromNUBAN: "9020000011", FromName: "TUNDE BELLO", ToNUBAN: va.AccountNumber, Amount: 50_000, CreatedAt: t0}, t0)
		return ans.Code, err
	}
	poolBalance := func() int64 {
		n, err := b.L.Balance(ctx, bank.CustomerAccount(bz.PoolNUBAN))
		chk(t, err)
		return n
	}
	steps := []struct {
		name string
		run  func() error
		want error
		msg  string
	}{
		{"same ref and name again", func() error {
			again, err := b.AddVirtualAccount(ctx, bz.ID, "ada-1", "ADA OBI", t0)
			if err == nil && again.AccountNumber != va.AccountNumber {
				t.Fatalf("again %+v", again)
			}
			return err
		}, nil, ""},
		{"same ref, other name", func() error {
			_, err := b.AddVirtualAccount(ctx, bz.ID, "ada-1", "OTHER", t0)
			return err
		}, ledger.ErrIdempotency, "virtual account ada-1: " + ledger.ErrIdempotency.Error()},
		{"name enquiry", func() error {
			name, err := b.NameEnquiry(ctx, va.AccountNumber)
			if err == nil && name != "APP NAME/ADA OBI" {
				t.Fatalf("name %q", name)
			}
			return err
		}, nil, ""},
		{"credit lands in the pool", func() error {
			code, err := credit(1)
			if err == nil && (code != nip.OK || poolBalance() != 50_000) {
				t.Fatalf("code %s, pool %d", code, poolBalance())
			}
			return err
		}, nil, ""},
		{"remove the business while the account is open", func() error { return b.RemoveBusiness(ctx, bz.ID, t0) }, bank.ErrOpenAccounts, "bank: customer has open accounts: business " + bz.ID + " still has 1 open virtual account; close them first"},
		{"close", func() error { return b.CloseVirtualAccount(ctx, bz.ID, "ada-1", t0) }, nil, ""},
		{"close again", func() error { return b.CloseVirtualAccount(ctx, bz.ID, "ada-1", t0) }, nil, ""},
		{"name enquiry after close", func() error {
			_, err := b.NameEnquiry(ctx, va.AccountNumber)
			return err
		}, nip.ErrInvalidAccount, "name enquiry " + va.AccountNumber + ": account is closed: " + nip.ErrInvalidAccount.Error()},
		{"credit after close is refused", func() error {
			code, err := credit(2)
			if err == nil && (code != nip.InvalidAccount || poolBalance() != 50_000) {
				t.Fatalf("code %s, pool %d", code, poolBalance())
			}
			return err
		}, nil, ""},
		{"close an unknown ref", func() error { return b.CloseVirtualAccount(ctx, bz.ID, "nobody", t0) }, bank.ErrUnknownVirtualAccount, "bank: unknown virtual account: nobody"},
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
}
