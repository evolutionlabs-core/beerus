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
	"time"

	"github.com/evolutionlabs-core/beerus/internal/bank"
	"github.com/evolutionlabs-core/beerus/internal/config"
	"github.com/evolutionlabs-core/beerus/internal/control"
	"github.com/evolutionlabs-core/beerus/internal/nip"
	"github.com/evolutionlabs-core/beerus/internal/web"
)

type businessBank struct {
	Code string `json:"code"`
	Name string `json:"name"`
	id   string
}

type businessAccount struct {
	AccountNumber string `json:"account_number"`
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Status        string `json:"status"`
	Currency      string `json:"currency"`
	Balance       int64  `json:"balance_minor"`
}

const poolKind = "pool"

type nameEnquiryResult struct {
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

type transferStatus struct {
	Reference    string `json:"reference"`
	Kind         string `json:"kind"`
	SessionID    string `json:"session_id,omitempty"`
	Status       string `json:"status"`
	ResponseCode string `json:"response_code,omitempty"`
}

var referencePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

const badReference = "An Idempotency-Key of 1 to 64 letters, digits, - or _ is required."

type virtualRequest struct {
	CustomerRef string `json:"customer_ref"`
	Name        string `json:"name"`
}

type businessLine struct {
	StatementLine
	AccountNumber string `json:"account_number,omitempty"`
	CustomerRef   string `json:"customer_ref,omitempty"`
}

type businessHandler func(w http.ResponseWriter, r *http.Request, bk Book, bz bank.Business)

func banksOf(ctx context.Context, dir Host) ([]businessBank, error) {
	if err := dir.RefreshBanks(ctx); err != nil {
		return nil, err
	}
	own := dir.Bank()
	out := []businessBank{{Code: own.NIPCode, Name: own.Name, id: own.ID}}
	for _, b := range dir.Directory() {
		if b.ID != own.ID {
			out = append(out, businessBank{Code: b.NIPCode, Name: b.Name, id: b.ID})
		}
	}
	slices.SortFunc(out, func(a, b businessBank) int { return cmp.Compare(a.Name, b.Name) })
	return out, nil
}

func bankByCode(ctx context.Context, dir Host, code string) (businessBank, error) {
	banks, err := banksOf(ctx, dir)
	if err != nil {
		return businessBank{}, err
	}
	i := slices.IndexFunc(banks, func(b businessBank) bool { return b.Code == code })
	if i < 0 {
		return businessBank{}, control.Refused(http.StatusUnprocessableEntity, nip.SystemError, "unknown_bank", fmt.Errorf("no bank has code %q; GET /business/v1/banks lists them", code))
	}
	return banks[i], nil
}

func validNUBAN(n string) bool {
	return len(n) == nubanDigits && strings.Trim(n, "0123456789") == ""
}

func (s *Banking) BusinessAPI(dir Host) http.Handler {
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
		pool, err := poolAccount(r.Context(), bk, bz)
		if err != nil {
			s.Error(w, r, err)
			return
		}
		web.WriteJSON(w, http.StatusOK, web.ListPage([]businessAccount{pool}, ""))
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
		res, err := businessNameEnquiry(r.Context(), dir, bk, q.Get("bank_code"), nuban)
		if err != nil {
			s.Error(w, r, err)
			return
		}
		web.WriteJSON(w, http.StatusOK, res)
	}))
	mux.HandleFunc("POST /business/v1/transfers/quote", authed(func(w http.ResponseWriter, r *http.Request, bk Book, bz bank.Business) {
		var req quoteRequest
		if err := web.DecodeBody(r, &req); err != nil {
			web.WriteError(w, r, http.StatusBadRequest, "invalid_request", `Send {"bank_code":"BANK_CODE","account_number":"ACCOUNT_NUMBER","amount_minor":2500000}.`)
			return
		}
		res, err := businessQuote(r.Context(), dir, bk, bz, req)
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
		res, err := businessSend(r.Context(), dir, bk, bz, ref, req, s.Clock.Now())
		s.transferReply(w, r, res, err)
	}))
	mux.HandleFunc("GET /business/v1/transfers/{reference}", authed(func(w http.ResponseWriter, r *http.Request, bk Book, bz bank.Business) {
		st, err := businessTransferStatus(r.Context(), id, bk, bz, r.PathValue("reference"))
		switch {
		case errors.Is(err, bank.ErrUnknownTransfer):
			web.WriteError(w, r, http.StatusNotFound, "not_found", "No transfer has that reference.")
		case err != nil:
			s.statusError(w, r, st.SessionID, err)
		default:
			web.WriteJSON(w, http.StatusOK, st)
		}
	}))
	mux.HandleFunc("POST /business/v1/virtual-accounts", authed(func(w http.ResponseWriter, r *http.Request, bk Book, bz bank.Business) {
		var req virtualRequest
		if err := web.DecodeBody(r, &req); err != nil || !referencePattern.MatchString(req.CustomerRef) {
			web.WriteError(w, r, http.StatusBadRequest, "invalid_request", `Send {"customer_ref":"CUSTOMER_REF","name":"CUSTOMER_NAME"}. customer_ref is 1 to 64 letters, digits, - or _.`)
			return
		}
		va, err := bk.Bank.AddVirtualAccount(r.Context(), bz.ID, req.CustomerRef, req.Name, s.Clock.Now())
		if err != nil {
			s.Error(w, r, err)
			return
		}
		web.WriteJSON(w, http.StatusOK, va)
	}))
	mux.HandleFunc("POST /business/v1/virtual-accounts/{customer_ref}/close", authed(func(w http.ResponseWriter, r *http.Request, bk Book, bz bank.Business) {
		ref := r.PathValue("customer_ref")
		if err := bk.Bank.CloseVirtualAccount(r.Context(), bz.ID, ref, s.Clock.Now()); err != nil {
			s.Error(w, r, err)
			return
		}
		web.WriteJSON(w, http.StatusOK, map[string]string{"customer_ref": ref, "status": bank.VirtualClosed})
	}))
	mux.HandleFunc("GET /business/v1/statement", authed(func(w http.ResponseWriter, r *http.Request, bk Book, bz bank.Business) {
		limit, cursor, err := ListParams(r)
		if err != nil {
			s.Error(w, r, err)
			return
		}
		lines, next, err := businessStatement(r.Context(), bk, bz, limit, cursor)
		if err != nil {
			s.Error(w, r, err)
			return
		}
		web.WriteJSON(w, http.StatusOK, web.ListPage(lines, next))
	}))
	mux.HandleFunc("GET /business/v1/credits/{session_id}", authed(func(w http.ResponseWriter, r *http.Request, bk Book, bz bank.Business) {
		credit, err := bk.Bank.BusinessCredit(r.Context(), bz, r.PathValue("session_id"))
		if err != nil {
			s.Error(w, r, err)
			return
		}
		web.WriteJSON(w, http.StatusOK, credit)
	}))
	mux.HandleFunc("/business/v1/", func(w http.ResponseWriter, r *http.Request) {
		web.WriteError(w, r, http.StatusNotFound, "not_found", "No such endpoint.")
	})
	return web.WithRequestID(mux)
}

func businessKey(bz bank.Business, ref string) string {
	return bank.BusinessSendKey(bz.ID, ref)
}

func businessSend(ctx context.Context, dir Host, bk Book, bz bank.Business, ref string, req quoteRequest, at time.Time) (control.TransferResult, error) {
	to, err := bankByCode(ctx, dir, req.BankCode)
	if err != nil {
		return control.TransferResult{}, err
	}
	send := control.TransferRequest{FromBank: dir.Bank().ID, From: bz.PoolNUBAN, ToBank: to.id, To: req.AccountNumber, Amount: req.Amount, Narration: req.Narration, Key: businessKey(bz, ref)}
	if err := CheckRequest(send); err != nil {
		return control.TransferResult{}, err
	}
	claim := bank.BusinessTransfer{Reference: ref, ToBank: to.id, ToNUBAN: req.AccountNumber, Amount: req.Amount, Narration: req.Narration}
	if err := bk.Bank.ClaimReference(ctx, bz.ID, claim, at); err != nil {
		return control.TransferResult{}, err
	}
	res, err := bk.Send.Transfer(ctx, send)
	var te *control.TransferError
	if errors.As(err, &te) && res.SessionID == "" {
		if rerr := bk.Bank.RefuseTransfer(ctx, bz.ID, ref, te.Code); rerr != nil {
			return res, errors.Join(err, rerr)
		}
	}
	return res, err
}

func businessTransferStatus(ctx context.Context, own string, bk Book, bz bank.Business, ref string) (transferStatus, error) {
	t, err := bk.Bank.BusinessTransfer(ctx, bz.ID, ref)
	if err != nil {
		return transferStatus{}, err
	}
	key := businessKey(bz, ref)
	kind := "nip"
	if t.ToBank == own {
		kind = "internal"
		posted, err := bk.Bank.HasOwnTransfer(ctx, key)
		if err != nil || posted {
			return transferStatus{Reference: ref, Kind: kind, Status: nip.Success, ResponseCode: nip.OK}, err
		}
	} else {
		prior, found, err := bk.Bank.PriorNIPSend(ctx, bank.SendKey(key))
		if err != nil {
			return transferStatus{}, err
		}
		if found {
			return sentStatus(ctx, bk, ref, prior.SessionID)
		}
	}
	if t.RefusedCode != "" {
		return transferStatus{Reference: ref, Kind: kind, Status: nip.Failed, ResponseCode: t.RefusedCode}, nil
	}
	return transferStatus{Reference: ref, Kind: kind, Status: nip.Pending}, nil
}

func sentStatus(ctx context.Context, bk Book, ref, sid string) (transferStatus, error) {
	sess, err := bk.Send.StatusQuery(ctx, sid)
	switch {
	case errors.Is(err, ErrSendRefused), errors.Is(err, control.ErrNoSend):
		return refusedStatus(ref, sid), nil
	case err != nil:
		return transferStatus{SessionID: sid}, err
	}
	return nipStatus(ref, sess), nil
}

func nipStatus(ref string, sess control.NIPSession) transferStatus {
	st := transferStatus{Reference: ref, Kind: "nip", SessionID: sess.ID, Status: nip.Failed, ResponseCode: sess.Status}
	switch sess.Status {
	case sessionOK:
		st.Status = nip.Success
	case sessionOpen:
		st.Status, st.ResponseCode = nip.Pending, ""
	}
	return st
}

func refusedStatus(ref, sid string) transferStatus {
	return transferStatus{Reference: ref, Kind: "nip", SessionID: sid, Status: nip.Failed, ResponseCode: nip.SystemError}
}

func poolAccount(ctx context.Context, bk Book, bz bank.Business) (businessAccount, error) {
	acc, err := bk.Bank.L.AccountByNUBAN(ctx, bz.PoolNUBAN)
	if err != nil {
		return businessAccount{}, err
	}
	bal, err := bk.Bank.L.Balance(ctx, acc.Code)
	if err != nil {
		return businessAccount{}, err
	}
	return businessAccount{AccountNumber: acc.NUBAN, Name: acc.Name, Kind: poolKind, Status: acc.Status, Currency: acc.Currency, Balance: bal}, nil
}

func businessNameEnquiry(ctx context.Context, dir Host, bk Book, code, nuban string) (nameEnquiryResult, error) {
	to, err := bankByCode(ctx, dir, code)
	if err != nil {
		return nameEnquiryResult{}, err
	}
	name, err := bk.Send.NameEnquiry(ctx, to.id, nuban)
	if err != nil {
		return nameEnquiryResult{}, err
	}
	return nameEnquiryResult{BankCode: to.Code, BankName: to.Name, AccountNumber: nuban, AccountName: name}, nil
}

func businessQuote(ctx context.Context, dir Host, bk Book, bz bank.Business, req quoteRequest) (control.TransferResult, error) {
	to, err := bankByCode(ctx, dir, req.BankCode)
	if err != nil {
		return control.TransferResult{}, err
	}
	return bk.Send.Quote(ctx, control.TransferRequest{FromBank: dir.Bank().ID, From: bz.PoolNUBAN, ToBank: to.id, To: req.AccountNumber, Amount: req.Amount, Narration: req.Narration})
}

func businessStatement(ctx context.Context, bk Book, bz bank.Business, limit int, cursor string) ([]businessLine, string, error) {
	lines, next, err := bk.Bank.BusinessStatement(ctx, bz, limit, cursor)
	if err != nil {
		return nil, "", err
	}
	out := make([]businessLine, 0, len(lines))
	for _, l := range lines {
		ev := l.Event
		out = append(out, businessLine{StatementLine: StatementLine{Seq: ev.Seq, Amount: ev.Amount, BalanceAfter: ev.BalanceAfter, PostedAt: ev.PostedAt, ValueDate: ev.ValueDate.String(), Narration: ev.Narration, SessionID: ev.SessionID},
			AccountNumber: l.AccountNumber, CustomerRef: l.CustomerRef})
	}
	return out, next, nil
}

func unauthenticated(w http.ResponseWriter, r *http.Request) {
	web.WriteError(w, r, http.StatusUnauthorized, "unauthenticated", "Send your business key as Authorization: Bearer BUSINESS_KEY.")
}
