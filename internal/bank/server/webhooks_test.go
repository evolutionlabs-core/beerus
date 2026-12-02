package server

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/evolutionlabs-core/beerus/internal/bank"
	"github.com/evolutionlabs-core/beerus/internal/bank/banktest"
	"github.com/evolutionlabs-core/beerus/internal/clock"
	"github.com/evolutionlabs-core/beerus/internal/config"
)

func TestWebhookDelivery(t *testing.T) {
	t.Parallel()
	a := newAdminBank(t)
	ctx := context.Background()
	bz, err := a.books.AddBusiness(ctx, "biz", "APP NAME", "https://app.example/hooks", config.HashKey("key"), adminNow)
	chk(t, err)
	_, err = a.books.Credit(ctx, bank.NIPCredit{SessionID: banktest.Session("000015", 1), FromCode: "000015", FromBankName: "Bank B", FromNUBAN: "9020000011", FromName: "TUNDE BELLO", ToNUBAN: bz.PoolNUBAN, Amount: 100_000, CreatedAt: adminNow}, adminNow)
	chk(t, err)
	_, priv, err := ed25519.GenerateKey(nil)
	chk(t, err)
	reply := http.StatusInternalServerError
	var seen *http.Request
	var body []byte
	hooks := &Webhooks{books: func() *bank.Bank { return a.books }, key: config.SigningKey{Private: priv}, clock: clock.New(), log: a.srv.banking.Log,
		client: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			seen = r
			body, _ = io.ReadAll(r.Body)
			return &http.Response{StatusCode: reply, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
		})}}
	status := func() bank.Webhook {
		list, _, err := a.books.Webhooks(ctx, 1, "")
		chk(t, err)
		return list[0]
	}
	chk(t, hooks.tick(ctx))
	if w := status(); w.Status != bank.WebhookPending || w.Attempts != 1 || w.LastError != "HTTP 500" {
		t.Fatalf("after a 500: %+v", w)
	}
	id, ts := seen.Header.Get("webhook-id"), seen.Header.Get("webhook-timestamp")
	sig, _ := strings.CutPrefix(seen.Header.Get("webhook-signature"), "v1a,")
	raw, err := base64.StdEncoding.DecodeString(sig)
	chk(t, err)
	if _, err := strconv.ParseInt(ts, 10, 64); err != nil || !ed25519.Verify(priv.Public().(ed25519.PublicKey), []byte(id+"."+ts+"."+string(body)), raw) || seen.URL.String() != "https://app.example/hooks" {
		t.Fatalf("headers %v url %s", seen.Header, seen.URL)
	}
	chk(t, hooks.tick(ctx))
	if w := status(); w.Attempts != 1 {
		t.Fatalf("sent again before it was due: %+v", w)
	}
	reply = http.StatusOK
	chk(t, a.books.ReplayWebhook(ctx, id, clock.New().Real()))
	chk(t, hooks.tick(ctx))
	if w := status(); w.Status != "delivered" || w.LastError != "" {
		t.Fatalf("after a 200: %+v", w)
	}
}
