package server

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/evolutionlabs-core/beerus/internal/config"
	"github.com/evolutionlabs-core/beerus/internal/world"
)

func TestBusinessAPI(t *testing.T) {
	t.Parallel()
	a := newAdminBank(t)
	ctx := context.Background()
	bz, err := a.books.AddBusiness(ctx, "biz", "APP NAME", config.HashKey("good-key"), adminNow)
	chk(t, err)
	_, err = a.books.CashDeposit(ctx, "fund-pool", bz.PoolNUBAN, 1_000_000, adminNow)
	chk(t, err)
	a.srv.dirMu.Lock()
	a.srv.dirBanks = []*config.Bank{{ID: "bank-a", Name: "Bank A", NIPCode: "000014"}, {ID: "bank-b", Name: "Bank B", NIPCode: "000015"}}
	a.srv.dirAt = a.srv.clock.Real()
	a.srv.dirMu.Unlock()
	api := a.srv.Banking().BusinessAPI(a.srv)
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
		{"unknown endpoint", "good-key", "GET", "/business/v1/nope", "", 404, apiError("not_found", "No such endpoint.")},
	}
	for _, r := range rows {
		req := httptest.NewRequest(r.method, r.path, strings.NewReader(r.body))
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
