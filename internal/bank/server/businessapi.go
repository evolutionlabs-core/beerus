package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/evolutionlabs-core/beerus/internal/bank"
	"github.com/evolutionlabs-core/beerus/internal/bank/ledger"
	"github.com/evolutionlabs-core/beerus/internal/config"
	"github.com/evolutionlabs-core/beerus/internal/control"
	"github.com/evolutionlabs-core/beerus/internal/nip"
	"github.com/evolutionlabs-core/beerus/internal/web"
)

type directory interface {
	Bank() config.Bank
	RefreshBanks(ctx context.Context) error
	Directory() []*config.Bank
}

type BusinessBank struct {
	Code string `json:"code"`
	Name string `json:"name"`
	id   string
}

type BusinessAccount struct {
	AccountNumber string `json:"account_number"`
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Status        string `json:"status"`
	Currency      string `json:"currency"`
	Balance       int64  `json:"balance_minor"`
}

const poolKind = "pool"

type NameEnquiryResult struct {
	BankCode      string `json:"bank_code"`
	BankName      string `json:"bank_name"`
	AccountNumber string `json:"account_number"`
	AccountName   string `json:"account_name"`
}

type quoteRequest struct {
	BankCode      string `json:"bank_code"`
	AccountNumber string `json:"account_number"`
	Amount        int64  `json:"amount_minor"`
	Narration     string `json:"narration"`
}

type TransferStatus struct {
	Reference    string `json:"reference"`
	Kind         string `json:"kind"`
	SessionID    string `json:"session_id,omitempty"`
	Status       string `json:"status"`
	ResponseCode string `json:"response_code"`
}

var referencePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

const badReference = "An Idempotency-Key of 1 to 64 letters, digits, - or _ is required."

type businessHandler func(w http.ResponseWriter, r *http.Request, bk Book, bz bank.Business)

func banksOf(ctx context.Context, dir directory) ([]BusinessBank, error) {
	if err := dir.RefreshBanks(ctx); err != nil {
		return nil, err
	}
	own := dir.Bank()
	out := []BusinessBank{{Code: own.NIPCode, Name: own.Name, id: own.ID}}
	for _, b := range dir.Directory() {
		if b.ID != own.ID {
			out = append(out, BusinessBank{Code: b.NIPCode, Name: b.Name, id: b.ID})
		}
	}
	slices.SortFunc(out, func(a, b BusinessBank) int { return cmp.Compare(a.Name, b.Name) })
	return out, nil
}

func bankByCode(ctx context.Context, dir directory, code string) (BusinessBank, error) {
	banks, err := banksOf(ctx, dir)
	if err != nil {
		return BusinessBank{}, err
	}
	i := slices.IndexFunc(banks, func(b BusinessBank) bool { return b.Code == code })
	if i < 0 {
		return BusinessBank{}, control.Refused(http.StatusUnprocessableEntity, nip.SystemError, "unknown_bank", fmt.Errorf("no bank has code %q; GET /business/v1/banks lists them", code))
	}
	return banks[i], nil
}

func validNUBAN(n string) bool {
	return len(n) == nubanDigits && strings.Trim(n, "0123456789") == ""
}

func (s *Banking) BusinessAPI(dir directory) http.Handler {
	id := dir.Bank().ID
	authed := func(next businessHandler) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			bk, err := s.Src.Book(id)
			if err == nil && bk.Phase == config.PhaseClosed {
				web.WriteError(w, r, http.StatusConflict, "bank_closed", bk.Name+" is closed.")
				return
			}
			if err != nil || bk.Bank == nil || bk.Send == nil || s.Src.Refusing(id) {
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
			next(w, r, bk, bz)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /business/v1/business", authed(func(w http.ResponseWriter, r *http.Request, _ Book, bz bank.Business) {
		web.WriteJSON(w, http.StatusOK, bz)
	}))
	mux.HandleFunc("GET /business/v1/accounts", authed(func(w http.ResponseWriter, r *http.Request, bk Book, bz bank.Business) {
		acc, err := bk.Bank.L.AccountByNUBAN(r.Context(), bz.PoolNUBAN)
		if err != nil {
			s.Error(w, r, err)
			return
		}
		bal, err := bk.Bank.L.Balance(r.Context(), acc.Code)
		if err != nil {
			s.Error(w, r, err)
			return
		}
		pool := BusinessAccount{AccountNumber: acc.NUBAN, Name: acc.Name, Kind: poolKind, Status: acc.Status, Currency: acc.Currency, Balance: bal}
		web.WriteJSON(w, http.StatusOK, web.ListPage([]BusinessAccount{pool}, ""))
	}))
	mux.HandleFunc("GET /business/v1/banks", authed(func(w http.ResponseWriter, r *http.Request, _ Book, _ bank.Business) {
		banks, err := banksOf(r.Context(), dir)
		if err != nil {
			s.Error(w, r, err)
			return
		}
		web.WriteJSON(w, http.StatusOK, web.ListPage(banks, ""))
	}))
	mux.HandleFunc("GET /business/v1/name-enquiry", authed(func(w http.ResponseWriter, r *http.Request, bk Book, _ bank.Business) {
		q := r.URL.Query()
		nuban := q.Get("account_number")
		if !validNUBAN(nuban) {
			web.WriteError(w, r, http.StatusBadRequest, "invalid_request", "account_number must have 10 digits.")
			return
		}
		to, err := bankByCode(r.Context(), dir, q.Get("bank_code"))
		if err != nil {
			s.Error(w, r, err)
			return
		}
		name, err := bk.Send.NameEnquiry(r.Context(), to.id, nuban)
		if err != nil {
			s.Error(w, r, err)
			return
		}
		web.WriteJSON(w, http.StatusOK, NameEnquiryResult{BankCode: to.Code, BankName: to.Name, AccountNumber: nuban, AccountName: name})
	}))
	mux.HandleFunc("POST /business/v1/transfers/quote", authed(func(w http.ResponseWriter, r *http.Request, bk Book, bz bank.Business) {
		var req quoteRequest
		if err := web.DecodeBody(r, &req); err != nil {
			web.WriteError(w, r, http.StatusBadRequest, "invalid_request", `Send {"bank_code":"BANK_CODE","account_number":"ACCOUNT_NUMBER","amount_minor":2500000}.`)
			return
		}
		to, err := bankByCode(r.Context(), dir, req.BankCode)
		if err != nil {
			s.Error(w, r, err)
			return
		}
		res, err := bk.Send.Quote(r.Context(), control.TransferRequest{FromBank: id, From: bz.PoolNUBAN, ToBank: to.id, To: req.AccountNumber, Amount: req.Amount, Narration: req.Narration})
		s.transferReply(w, r, res, err)
	}))
	mux.HandleFunc("POST /business/v1/transfers", authed(func(w http.ResponseWriter, r *http.Request, bk Book, bz bank.Business) {
		ref := r.Header.Get("Idempotency-Key")
		if !referencePattern.MatchString(ref) {
			web.WriteError(w, r, http.StatusBadRequest, "invalid_request", badReference)
			return
		}
		var req quoteRequest
		if err := web.DecodeBody(r, &req); err != nil {
			web.WriteError(w, r, http.StatusBadRequest, "invalid_request", `Send {"bank_code":"BANK_CODE","account_number":"ACCOUNT_NUMBER","amount_minor":2500000,"narration":"NARRATION"}.`)
			return
		}
		to, err := bankByCode(r.Context(), dir, req.BankCode)
		if err != nil {
			s.Error(w, r, err)
			return
		}
		key := businessKey(bz, ref)
		if taken, err := otherPathTaken(r.Context(), bk.Bank, key, to.id == id); err != nil || taken {
			if err == nil {
				err = ledger.ErrIdempotency
			}
			s.Error(w, r, err)
			return
		}
		res, err := bk.Send.Transfer(r.Context(), control.TransferRequest{FromBank: id, From: bz.PoolNUBAN, ToBank: to.id, To: req.AccountNumber, Amount: req.Amount, Narration: req.Narration, Key: key})
		s.transferReply(w, r, res, err)
	}))
	mux.HandleFunc("GET /business/v1/transfers/{reference}", authed(func(w http.ResponseWriter, r *http.Request, bk Book, bz bank.Business) {
		ref := r.PathValue("reference")
		key := businessKey(bz, ref)
		prior, found, err := bk.Bank.PriorNIPSend(r.Context(), sendKeyPrefix+key)
		if err != nil {
			s.Error(w, r, err)
			return
		}
		if found {
			sess, err := bk.Send.StatusQuery(r.Context(), prior.SessionID)
			if errors.Is(err, ErrSendRefused) || errors.Is(err, control.ErrNoSend) {
				web.WriteJSON(w, http.StatusOK, refusedStatus(ref, prior.SessionID))
				return
			}
			s.statusReply(w, r, prior.SessionID, sess, err, func(sess control.NIPSession) any { return nipStatus(ref, sess) })
			return
		}
		own, err := bk.Bank.HasOwnTransfer(r.Context(), key)
		if err != nil {
			s.Error(w, r, err)
			return
		}
		if !own {
			web.WriteError(w, r, http.StatusNotFound, "not_found", "No transfer has that reference.")
			return
		}
		web.WriteJSON(w, http.StatusOK, TransferStatus{Reference: ref, Kind: "internal", Status: nip.Success, ResponseCode: nip.OK})
	}))
	mux.HandleFunc("/business/v1/", func(w http.ResponseWriter, r *http.Request) {
		web.WriteError(w, r, http.StatusNotFound, "not_found", "No such endpoint.")
	})
	return web.WithRequestID(mux)
}

func businessKey(bz bank.Business, ref string) string {
	return "biz:" + bz.ID + ":" + ref
}

func otherPathTaken(ctx context.Context, b *bank.Bank, key string, sameBank bool) (bool, error) {
	if sameBank {
		_, found, err := b.PriorNIPSend(ctx, sendKeyPrefix+key)
		return found, err
	}
	return b.HasOwnTransfer(ctx, key)
}

func nipStatus(ref string, sess control.NIPSession) TransferStatus {
	st := TransferStatus{Reference: ref, Kind: "nip", SessionID: sess.ID, ResponseCode: sess.Status}
	switch sess.Status {
	case sessionOK:
		st.Status = nip.Success
	case sessionOpen:
		st.Status = nip.Pending
	default:
		st.Status = nip.Failed
	}
	return st
}

func refusedStatus(ref, sid string) TransferStatus {
	return TransferStatus{Reference: ref, Kind: "nip", SessionID: sid, Status: nip.Failed, ResponseCode: nip.SystemError}
}

func unauthenticated(w http.ResponseWriter, r *http.Request) {
	web.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Send your business key as Authorization: Bearer BUSINESS_KEY.")
}
