package server

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/evolutionlabs-core/beerus/internal/bank"
	"github.com/evolutionlabs-core/beerus/internal/config"
	"github.com/evolutionlabs-core/beerus/internal/web"
)

type AddedBusiness struct {
	bank.Business
	Key string `json:"key"`
}

type businessRequest struct {
	Name string `json:"name"`
}

func (s *Banking) AddBusiness(ctx context.Context, bankID, key, name string) (AddedBusiness, error) {
	bk, err := s.activeBook(bankID)
	if err != nil {
		return AddedBusiness{}, err
	}
	secret, err := config.NewSecret()
	if err != nil {
		return AddedBusiness{}, err
	}
	bz, err := bk.Bank.AddBusiness(ctx, writeKey(key, "biz"), name, config.HashKey(secret), s.Clock.Now())
	if err != nil {
		return AddedBusiness{}, err
	}
	return AddedBusiness{Business: bz, Key: secret}, nil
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
	bz, err := s.AddBusiness(r.Context(), s.bankIDOf(r), key, req.Name)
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

type businessHandler func(w http.ResponseWriter, r *http.Request, bz bank.Business)

func (s *Banking) BusinessAPI(id string) http.Handler {
	authed := func(next businessHandler) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			bk, err := s.Src.Book(id)
			if err == nil && bk.Phase == config.PhaseClosed {
				web.WriteError(w, r, http.StatusConflict, "bank_closed", bk.Name+" is closed.")
				return
			}
			if err != nil || bk.Bank == nil || s.Src.Refusing(id) {
				w.Header().Set("Retry-After", retryAfter)
				web.WriteError(w, r, http.StatusServiceUnavailable, "unavailable", "The bank is not available right now. Try again soon.")
				return
			}
			key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || key == "" {
				unauthenticated(w, r)
				return
			}
			bz, err := bk.Bank.BusinessByKey(r.Context(), config.HashKey(key))
			if errors.Is(err, bank.ErrUnknownBusiness) {
				unauthenticated(w, r)
				return
			}
			if err != nil {
				s.Error(w, r, err)
				return
			}
			next(w, r, bz)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /business/v1/business", authed(func(w http.ResponseWriter, r *http.Request, bz bank.Business) {
		web.WriteJSON(w, http.StatusOK, bz)
	}))
	mux.HandleFunc("/business/v1/", func(w http.ResponseWriter, r *http.Request) {
		web.WriteError(w, r, http.StatusNotFound, "not_found", "No such endpoint.")
	})
	return web.WithRequestID(mux)
}

func unauthenticated(w http.ResponseWriter, r *http.Request) {
	web.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Send your business key as Authorization: Bearer BUSINESS_KEY.")
}
