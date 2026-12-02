package server

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/evolutionlabs-core/beerus/internal/config"
)

func TestDropResponse(t *testing.T) {
	t.Parallel()
	a := newAdminBank(t)
	a.srv.dirMu.Lock()
	a.srv.dirBanks = []*config.Bank{{ID: "bank-a", Name: "Bank A", NIPCode: "000014"}}
	a.srv.dirAt = a.srv.clock.Real()
	a.srv.dirMu.Unlock()
	if got := a.call("POST", "/v1/faults", `{"kind":"drop-response"}`, "drop-1"); got.status != 201 {
		t.Fatalf("arm: %d %s", got.status, got.body)
	}
	body := `{"from":"` + a.ada + `","to_bank":"bank-a","to":"` + a.bola + `","amount":"100"}`
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	r := httptest.NewRequest("POST", "/v1/transfers", strings.NewReader(body)).WithContext(ctx)
	r.RemoteAddr = "127.0.0.1:1"
	r.Header.Set("Authorization", "Bearer "+adminToken)
	r.Header.Set("Idempotency-Key", "trf-1")
	w := httptest.NewRecorder()
	a.srv.API().ServeHTTP(w, r)
	if w.Body.Len() != 0 || len(w.Header().Get("Content-Type")) != 0 {
		t.Fatalf("dropped answer was written: %d %q", w.Code, w.Body.String())
	}
	retry := a.call("POST", "/v1/transfers", body, "trf-1")
	if retry.status != 200 || !retry.replayed {
		t.Fatalf("retry: %d replayed %v %s", retry.status, retry.replayed, retry.body)
	}
	if got := a.call("GET", "/v1/accounts/"+a.bola, "", ""); !strings.Contains(got.body, `"balance_minor":110000`) {
		t.Fatalf("receiver after the retry: %s", got.body)
	}
	again := a.call("POST", "/v1/transfers", body, "trf-2")
	if again.status != 200 || again.replayed {
		t.Fatalf("next transfer is not dropped: %d %s", again.status, again.body)
	}
}
