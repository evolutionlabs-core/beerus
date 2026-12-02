package participant

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/evolutionlabs-core/beerus/internal/control"
	"github.com/evolutionlabs-core/beerus/internal/nip"
	"github.com/evolutionlabs-core/beerus/internal/web"
)

type delayedBank struct {
	BankID    string    `json:"bank_id"`
	UntilAt   time.Time `json:"until_at"`
	Transfers int       `json:"transfers"`
}

func (p *Participant) holds(ctx context.Context, now time.Time) (map[string]bool, []delayedBank, error) {
	held := map[string]bool{}
	delayed := []delayedBank{}
	live := slices.DeleteFunc(p.faults.Live(now), func(f control.Fault) bool { return f.Kind != control.FaultSettlementDelay })
	if len(live) == 0 {
		return held, delayed, nil
	}
	dir, err := p.store.Directory(ctx)
	if err != nil {
		return nil, nil, err
	}
	codes := map[string]string{}
	for _, in := range dir {
		codes[in.ID] = in.NIPCode
	}
	for _, f := range live {
		code, ok := codes[f.Bank]
		if !ok {
			continue
		}
		n, err := p.store.UnsettledWith(ctx, code)
		if err != nil {
			return nil, nil, err
		}
		held[code] = true
		delayed = append(delayed, delayedBank{BankID: f.Bank, UntilAt: *f.Until, Transfers: n})
	}
	return held, delayed, nil
}

func (p *Participant) listFaults(w http.ResponseWriter, r *http.Request) {
	data := []control.Fault{}
	for _, f := range p.faults.Live(p.clock.Now()) {
		if bank := r.URL.Query().Get("bank"); bank == "" || f.Bank == bank {
			data = append(data, f)
		}
	}
	web.WriteJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (p *Participant) addFault(w http.ResponseWriter, r *http.Request) {
	var req control.FaultRequest
	if err := web.DecodeBody(r, &req); err != nil || req.Bank == "" || req.Kind != control.FaultSettlementDelay {
		web.WriteError(w, r, http.StatusBadRequest, "invalid_request", `Send {"kind":"settlement-delay","bank":"BANK_ID","for":"2h"}.`)
		return
	}
	_, err := p.store.Member(r.Context(), req.Bank)
	switch {
	case errors.Is(err, nip.ErrUnknownInstitution):
		unknownBank(w, r, req.Bank)
		return
	case err != nil:
		p.unavailable(w, r, "bank not read", err)
		return
	}
	now := p.clock.Now()
	f, err := control.NewFault(req, now)
	if err != nil {
		web.WriteError(w, r, http.StatusUnprocessableEntity, "invalid_request", strings.TrimPrefix(err.Error(), control.ErrInvalid.Error()+": "))
		return
	}
	f.ID, f.Bank = control.FaultID(r.Header.Get("Idempotency-Key")), req.Bank
	p.faults.Add(f, now)
	web.WriteJSON(w, http.StatusCreated, f)
}

func (p *Participant) clearFaults(w http.ResponseWriter, r *http.Request) {
	web.WriteJSON(w, http.StatusOK, map[string]int{"cleared": p.faults.Clear(r.URL.Query().Get("bank"), p.clock.Now())})
}
