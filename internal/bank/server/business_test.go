package server

import (
	"context"
	"testing"
)

func TestAddBusinessGivesAPIURL(t *testing.T) {
	a := newAdminBank(t)
	added, err := a.srv.banking.AddBusiness(context.Background(), "bank-a", "biz-url", "URL APP", "")
	chk(t, err)
	if want := "http://bank-a.localhost:7455/business/v1"; added.APIURL != want || added.Key == "" {
		t.Fatalf("api_url %q, key %q; want %q and a key", added.APIURL, added.Key, want)
	}
}
