package server

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/evolutionlabs-core/beerus/internal/bank"
	"github.com/evolutionlabs-core/beerus/internal/config"
	"github.com/evolutionlabs-core/beerus/internal/control"
	"github.com/evolutionlabs-core/beerus/internal/nip"
	"github.com/evolutionlabs-core/beerus/internal/world"
)

func TestBusinessAPI(t *testing.T) {
	t.Parallel()
	a := newAdminBank(t)
	ctx := context.Background()
	bz, err := a.books.AddBusiness(ctx, "biz", "APP NAME", "", config.HashKey("good-key"), adminNow)
	chk(t, err)
	_, err = a.books.CashDeposit(ctx, "fund-pool", bz.PoolNUBAN, 1_000_000, adminNow)
	chk(t, err)
	a.srv.dirMu.Lock()
	a.srv.dirBanks = []*config.Bank{{ID: "bank-a", Name: "Bank A", NIPCode: "000014"}, {ID: "bank-b", Name: "Bank B", NIPCode: "000015"}}
	a.srv.dirAt = a.srv.clock.Real()
	a.srv.dirMu.Unlock()
	api := a.srv.Banking().BusinessAPI(a.srv)
	chk(t, a.books.ClaimReference(ctx, bz.ID, bank.BusinessTransfer{Reference: "inflight", ToBank: "bank-b", ToNUBAN: a.ada, Amount: 100}, adminNow))
	nobody := world.NUBAN("014", 999)
	unauth := apiError("unauthenticated", "Send your business key as Authorization: Bearer BUSINESS_KEY.")
	rows := []struct {
		name, key, method, path, body string
		status                        int
		want                          string
	}{
		{"no key", "", "GET", "/business/v1/business", "", 401, unauth},
		{"wrong key", "bad-key", "GET", "/business/v1/business", "", 401, unauth},
		{"the business", "good-key", "GET", "/business/v1/business", "", 200, `"pool_nuban":"` + bz.PoolNUBAN + `"`},
		{"the pool account", "good-key", "GET", "/business/v1/accounts", "", 200, `"account_number":"` + bz.PoolNUBAN + `","name":"APP NAME"`},
		{"pool balance", "good-key", "GET", "/business/v1/accounts", "", 200, `"balance_minor":1000000`},
		{"banks by name", "good-key", "GET", "/business/v1/banks", "", 200, `{"data":[{"code":"000014","name":"Bank A"},{"code":"000015","name":"Bank B"}]}`},
		{"name enquiry at the same bank", "good-key", "GET", "/business/v1/name-enquiry?bank_code=000014&account_number=" + a.ada, "", 200, `{"bank_code":"000014","bank_name":"Bank A","account_number":"` + a.ada + `","account_name":"ADA OBI"}`},
		{"name enquiry with no such account", "good-key", "GET", "/business/v1/name-enquiry?bank_code=000014&account_number=" + nobody, "", 422, apiError("no_record", "Bank A has no such account.")},
		{"name enquiry with a bad check digit", "good-key", "GET", "/business/v1/name-enquiry?bank_code=000014&account_number=0140000999", "", 422, apiError("invalid_account", "That is not a valid account at Bank A.")},
		{"name enquiry with a short number", "good-key", "GET", "/business/v1/name-enquiry?bank_code=000014&account_number=123", "", 400, apiError("invalid_request", "account_number must have 10 digits.")},
		{"name enquiry at an unknown bank", "good-key", "GET", "/business/v1/name-enquiry?bank_code=999999&account_number=" + a.ada, "", 422, apiError("unknown_bank", `No bank has code "999999"; GET /business/v1/banks lists them.`)},
		{"quote to the same bank", "good-key", "POST", "/business/v1/transfers/quote", `{"bank_code":"000014","account_number":"` + a.ada + `","amount_minor":250000}`, 200, `"kind":"internal","from_bank":"bank-a","from":"` + bz.PoolNUBAN + `"`},
		{"quote above the pool balance", "good-key", "POST", "/business/v1/transfers/quote", `{"bank_code":"000014","account_number":"` + a.ada + `","amount_minor":2000000}`, 422, `"code":"insufficient_funds"`},
		{"quote of zero", "good-key", "POST", "/business/v1/transfers/quote", `{"bank_code":"000014","account_number":"` + a.ada + `","amount_minor":0}`, 400, `"message":"Amount must be above zero."`},
		{"send without a key", "good-key", "POST", "/business/v1/transfers", `{"bank_code":"000014","account_number":"` + a.ada + `","amount_minor":100000}`, 400, apiError("invalid_request", badReference)},
		{"send", "good-key", "POST", "/business/v1/transfers|t1", `{"bank_code":"000014","account_number":"` + a.ada + `","amount_minor":100000}`, 200, `"kind":"internal","from_bank":"bank-a","from":"` + bz.PoolNUBAN + `"`},
		{"send again with the same key", "good-key", "POST", "/business/v1/transfers|t1", `{"bank_code":"000014","account_number":"` + a.ada + `","amount_minor":100000}`, 200, `"sender_balance_after_minor":900000`},
		{"same key, other amount", "good-key", "POST", "/business/v1/transfers|t1", `{"bank_code":"000014","account_number":"` + a.ada + `","amount_minor":200000}`, 422, `"code":"idempotency_key_reused"`},
		{"same key, other bank", "good-key", "POST", "/business/v1/transfers|t1", `{"bank_code":"000015","account_number":"` + a.ada + `","amount_minor":100000}`, 422, apiError("idempotency_key_reused", "That Idempotency-Key was used for a different request.")},
		{"a key with a slash", "good-key", "POST", "/business/v1/transfers|a/b", `{"bank_code":"000014","account_number":"` + a.ada + `","amount_minor":100000}`, 400, apiError("invalid_request", badReference)},
		{"status of a send", "good-key", "GET", "/business/v1/transfers/t1", "", 200, `{"reference":"t1","kind":"internal","status":"success","response_code":"00"}`},
		{"send above the pool balance", "good-key", "POST", "/business/v1/transfers|t2", `{"bank_code":"000014","account_number":"` + a.ada + `","amount_minor":5000000}`, 422, `"code":"insufficient_funds"`},
		{"status of a refused send", "good-key", "GET", "/business/v1/transfers/t2", "", 200, `{"reference":"t2","kind":"internal","status":"failed","response_code":"51"}`},
		{"status of a send still being set up", "good-key", "GET", "/business/v1/transfers/inflight", "", 200, `{"reference":"inflight","kind":"nip","status":"pending"}`},
		{"status of an unknown reference", "good-key", "GET", "/business/v1/transfers/nope", "", 404, apiError("not_found", "No transfer has that reference.")},
		{"virtual account", "good-key", "POST", "/business/v1/virtual-accounts", `{"customer_ref":"ada-1","name":"ADA OBI"}`, 200, `"customer_ref":"ada-1"`},
		{"virtual account name", "good-key", "POST", "/business/v1/virtual-accounts", `{"customer_ref":"ada-1","name":"ADA OBI"}`, 200, `"account_name":"APP NAME/ADA OBI","status":"active"`},
		{"virtual account with a bad ref", "good-key", "POST", "/business/v1/virtual-accounts", `{"customer_ref":"a/b","name":"ADA OBI"}`, 400, `"code":"invalid_request"`},
		{"close a virtual account", "good-key", "POST", "/business/v1/virtual-accounts/ada-1/close", "", 200, `{"customer_ref":"ada-1","status":"closed"}`},
		{"close an unknown virtual account", "good-key", "POST", "/business/v1/virtual-accounts/nobody/close", "", 404, apiError("not_found", "No virtual account has that customer_ref.")},
		{"statement", "good-key", "GET", "/business/v1/statement?limit=1", "", 200, `"amount_minor":1000000`},
		{"statement with a bad cursor", "good-key", "GET", "/business/v1/statement?cursor=x", "", 400, `"code":"invalid_cursor"`},
		{"unknown credit", "good-key", "GET", "/business/v1/credits/000014261114103000000000000099", "", 404, apiError("not_found", "No credit to your accounts has that session ID.")},
		{"unknown endpoint", "good-key", "GET", "/business/v1/nope", "", 404, apiError("not_found", "No such endpoint.")},
	}
	for _, r := range rows {
		path, ref, _ := strings.Cut(r.path, "|")
		req := httptest.NewRequest(r.method, path, strings.NewReader(r.body))
		if ref != "" {
			req.Header.Set("Idempotency-Key", ref)
		}
		if r.key != "" {
			req.Header.Set("Authorization", "Bearer "+r.key)
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		got := requestIDRef.ReplaceAllString(strings.TrimSpace(w.Body.String()), `"request_id":"req_ID"`)
		if w.Code != r.status || !strings.Contains(got, r.want) {
			t.Fatalf("%s: got %d %s, want %d %s", r.name, w.Code, got, r.status, r.want)
		}
	}
}

func TestNIPStatus(t *testing.T) {
	t.Parallel()
	rows := []struct {
		session, status, code string
	}{
		{sessionOK, nip.Success, nip.OK},
		{sessionOpen, nip.Pending, ""},
		{nip.InvalidAccount, nip.Failed, nip.InvalidAccount},
	}
	for _, r := range rows {
		got := nipStatus("ref", control.NIPSession{ID: "sid", Status: r.session})
		if got.Status != r.status || got.ResponseCode != r.code || got.SessionID != "sid" {
			t.Fatalf("%s: got %+v, want %s %q", r.session, got, r.status, r.code)
		}
	}
}
