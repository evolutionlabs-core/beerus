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

func (p *Participant) holdList() []control.Fault {
	p.holdMu.Lock()
	defer p.holdMu.Unlock()
	out := make([]control.Fault, 0, len(p.holds))
	for _, f := range p.holds {
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, b control.Fault) int { return strings.Compare(a.Bank, b.Bank) })
	return out
}

func (p *Participant) heldUntil(ctx context.Context, now time.Time) (map[string]time.Time, []delayedBank, error) {
	until := map[string]time.Time{}
	delayed := []delayedBank{}
	list := p.holdList()
	if len(list) == 0 {
		return until, delayed, nil
	}
	dir, err := p.store.Directory(ctx)
	if err != nil {
		return nil, nil, err
	}
	codes := map[string]string{}
	for _, in := range dir {
		codes[in.ID] = in.NIPCode
	}
	for _, f := range list {
		code, ok := codes[f.Bank]
		if !ok {
			continue
		}
		until[code] = *f.Until
		if !f.Live(now) {
			continue
		}
		n, err := p.store.UnsettledWith(ctx, code)
		if err != nil {
			return nil, nil, err
		}
		delayed = append(delayed, delayedBank{BankID: f.Bank, UntilAt: *f.Until, Transfers: n})
	}
	return until, delayed, nil
}

func (p *Participant) listFaults(w http.ResponseWriter, r *http.Request) {
	now := p.clock.Now()
	data := []control.Fault{}
	for _, f := range p.holdList() {
		if f.Live(now) {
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
	f.ID, f.Bank = control.FaultID(req.Bank+"|"+r.Header.Get("Idempotency-Key")), req.Bank
	p.holdMu.Lock()
	if p.holds == nil {
		p.holds = map[string]control.Fault{}
	}
	p.holds[req.Bank] = f
	p.holdMu.Unlock()
	web.WriteJSON(w, http.StatusCreated, f)
}

func (p *Participant) clearFaults(w http.ResponseWriter, r *http.Request) {
	bank := r.URL.Query().Get("bank")
	now := p.clock.Now()
	cleared := 0
	p.holdMu.Lock()
	for id, f := range p.holds {
		if (bank == "" || id == bank) && f.Live(now) {
			f.Until = &now
			p.holds[id] = f
			cleared++
		}
	}
	p.holdMu.Unlock()
	web.WriteJSON(w, http.StatusOK, map[string]int{"cleared": cleared})
}
