package bank_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/evolutionlabs-core/beerus/internal/bank"
	"github.com/evolutionlabs-core/beerus/internal/bank/banktest"
	"github.com/evolutionlabs-core/beerus/internal/config"
)

func TestBusinessWebhooks(t *testing.T) {
	b := newBank(t, "bank-a", "999001", "901", 0)
	bz, err := b.AddBusiness(ctx, "biz", "APP NAME", "https://app.example/hooks", config.HashKey("key"), t0)
	chk(t, err)
	quiet, err := b.AddBusiness(ctx, "quiet", "QUIET APP", "", config.HashKey("quiet"), t0)
	chk(t, err)
	va, err := b.AddVirtualAccount(ctx, bz.ID, "ada-1", "ADA OBI", t0)
	chk(t, err)
	credit := func(n int, to string) {
		t.Helper()
		_, err := b.Credit(ctx, bank.NIPCredit{SessionID: banktest.Session("999002", n), FromCode: "999002", FromBankName: "Bank B", FromNUBAN: "9020000011", FromName: "TUNDE BELLO", ToNUBAN: to, Amount: 500_000, CreatedAt: t0}, t0)
		chk(t, err)
	}
	send := func(n int, ref, code string) string {
		t.Helper()
		sid := banktest.Session("999001", n)
		_, _, err := b.SendNIP(ctx, bank.NIPSend{Key: bank.SendKey(bank.BusinessSendKey(bz.ID, ref)), From: bz.PoolNUBAN, Amount: 10_000, SessionID: sid, To: bank.Counterparty{Name: "CHIDI", AccountNumber: "9020000022", BankCode: "999002", BankName: "Bank B"}, At: t0, Request: []byte(`{}`), CheckAt: t0.Add(time.Hour)})
		chk(t, err)
		chk(t, b.FinishSend(ctx, sid, code, t0))
		return sid
	}
	credit(1, bz.PoolNUBAN)
	credit(1, bz.PoolNUBAN)
	credit(2, va.AccountNumber)
	credit(3, quiet.PoolNUBAN)
	chk(t, b.CloseVirtualAccount(ctx, bz.ID, "ada-1", t0))
	credit(4, va.AccountNumber)
	send(5, "pay-1", "00")
	send(6, "pay-2", "51")
	list, _, err := b.Webhooks(ctx, 10, "")
	chk(t, err)
	got := []string{}
	for _, w := range list {
		got = append(got, w.ID+" "+w.Status)
	}
	want := []string{
		"transfer.failed:" + bz.ID + ":pay-2 pending",
		"transfer.succeeded:" + bz.ID + ":pay-1 pending",
		"transfer.credited:" + banktest.Session("999002", 2) + " pending",
		"transfer.credited:" + banktest.Session("999002", 1) + " pending",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("webhooks %q, want %q", got, want)
	}
	if body := string(list[2].Body); !strings.Contains(body, `"customer_ref": "ada-1"`) || !strings.Contains(body, `"account_number": "`+va.AccountNumber+`"`) {
		t.Fatalf("virtual credit body %s", body)
	}
	if body := string(list[0].Body); !strings.Contains(body, `"reference": "pay-2"`) || !strings.Contains(body, `"response_code": "51"`) {
		t.Fatalf("failed send body %s", body)
	}
	chk(t, b.ReplayWebhook(ctx, list[0].ID, t0))
	if err := b.ReplayWebhook(ctx, "nope", t0); !errors.Is(err, bank.ErrUnknownWebhook) {
		t.Fatalf("replay unknown: %v", err)
	}
}
