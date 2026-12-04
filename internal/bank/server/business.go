package server

import (
	"context"
	"net/http"
	"net/url"

	"github.com/evolutionlabs-core/beerus/internal/bank"
	"github.com/evolutionlabs-core/beerus/internal/config"
	"github.com/evolutionlabs-core/beerus/internal/web"
)

type AddedBusiness struct {
	bank.Business
	Key    string `json:"key"`
	APIURL string `json:"api_url"`
}

type businessRequest struct {
	Name       string `json:"name"`
	WebhookURL string `json:"webhook_url"`
}

func (s *Banking) AddBusiness(ctx context.Context, bankID, key, name, webhookURL string) (AddedBusiness, error) {
	bk, err := s.activeBook(bankID)
	if err != nil {
		return AddedBusiness{}, err
	}
	secret, err := config.NewSecret()
	if err != nil {
		return AddedBusiness{}, err
	}
	bz, err := bk.Bank.AddBusiness(ctx, writeKey(key, "biz"), name, webhookURL, config.HashKey(secret), s.Clock.Now())
	if err != nil {
		return AddedBusiness{}, err
	}
	return AddedBusiness{Business: bz, Key: secret, APIURL: bk.BusinessURL}, nil
}

func (s *Banking) RekeyBusiness(ctx context.Context, bankID, id string) (string, error) {
	bk, err := s.activeBook(bankID)
	if err != nil {
		return "", err
	}
	secret, err := config.NewSecret()
	if err != nil {
		return "", err
	}
	if err := bk.Bank.RekeyBusiness(ctx, id, config.HashKey(secret)); err != nil {
		return "", err
	}
	return secret, nil
}

func (s *Banking) RemoveBusiness(ctx context.Context, bankID, id string) error {
	bk, err := s.activeBook(bankID)
	if err != nil {
		return err
	}
	return bk.Bank.RemoveBusiness(ctx, id, s.Clock.Now())
}

func (s *Banking) Businesses(ctx context.Context, bankID, status string, limit int, cursor string) ([]bank.Business, string, error) {
	bk, err := s.bankBook(bankID)
	if err != nil {
		return nil, "", err
	}
	return bk.Bank.Businesses(ctx, status, limit, cursor)
}

func (s *Banking) HandleBusinesses(w http.ResponseWriter, r *http.Request) {
	limit, cursor, err := ListParams(r)
	if err != nil {
		s.Error(w, r, err)
		return
	}
	data, next, err := s.Businesses(r.Context(), s.bankIDOf(r), r.URL.Query().Get("status"), limit, cursor)
	if err != nil {
		s.Error(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, web.ListPage(data, next))
}

func (s *Banking) HandleAddBusiness(w http.ResponseWriter, r *http.Request) {
	key, ok := web.IdempotencyKey(w, r)
	if !ok {
		return
	}
	var req businessRequest
	if err := web.DecodeBody(r, &req); err != nil {
		web.WriteError(w, r, http.StatusBadRequest, "invalid_request", `Send {"name":"APP_NAME"}.`)
		return
	}
	if req.WebhookURL != "" && !validWebhookURL(req.WebhookURL) {
		web.WriteError(w, r, http.StatusUnprocessableEntity, "invalid_request", "webhook_url must start with http:// or https://, like https://app.example/hooks.")
		return
	}
	bz, err := s.AddBusiness(r.Context(), s.bankIDOf(r), key, req.Name, req.WebhookURL)
	if err != nil {
		s.Error(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusCreated, bz)
}

func (s *Banking) HandleRekeyBusiness(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("business_id")
	secret, err := s.RekeyBusiness(r.Context(), s.bankIDOf(r), id)
	if err != nil {
		s.Error(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, map[string]string{"id": id, "key": secret})
}

func (s *Banking) HandleRemoveBusiness(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("business_id")
	if err := s.RemoveBusiness(r.Context(), s.bankIDOf(r), id); err != nil {
		s.Error(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, map[string]string{"id": id, "status": bank.BusinessRemoved})
}

func validWebhookURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
