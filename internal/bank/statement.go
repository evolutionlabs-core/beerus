package bank

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/evolutionlabs-core/beerus/internal/bank/ledger"
	"github.com/evolutionlabs-core/beerus/internal/clock"
)

var ErrUnknownCredit = errors.New("bank: unknown credit")

type BusinessLine struct {
	ledger.Event
	AccountNumber string
	CustomerRef   string
}

func (b *Bank) BusinessStatement(ctx context.Context, bz Business, limit int, cursor string) ([]BusinessLine, string, error) {
	evs, next, err := b.Statement(ctx, bz.PoolNUBAN, clock.Date{}, clock.Date{}, limit, cursor)
	if err != nil {
		return nil, "", err
	}
	sessions := []string{}
	for _, ev := range evs {
		if ev.SessionID != "" {
			sessions = append(sessions, ev.SessionID)
		}
	}
	rows, err := b.L.Pool().Query(ctx, `SELECT n.session_id, n.request->>'to_nuban', coalesce(v.customer_ref, '') FROM nip_answers n
		LEFT JOIN virtual_accounts v ON v.nuban = n.request->>'to_nuban' AND v.business_id = $2
		WHERE n.session_id = ANY($1) AND n.answer = 'credited'`, sessions, bz.ID)
	if err != nil {
		return nil, "", fmt.Errorf("read credits of the statement: %w", err)
	}
	defer rows.Close()
	type target struct{ nuban, ref string }
	to := map[string]target{}
	for rows.Next() {
		var sid string
		var t target
		if err := rows.Scan(&sid, &t.nuban, &t.ref); err != nil {
			return nil, "", fmt.Errorf("scan credit: %w", err)
		}
		to[sid] = t
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("read credits of the statement: %w", err)
	}
	out := make([]BusinessLine, 0, len(evs))
	for _, ev := range evs {
		t := to[ev.SessionID]
		out = append(out, BusinessLine{Event: ev, AccountNumber: t.nuban, CustomerRef: t.ref})
	}
	return out, next, nil
}

func (b *Bank) BusinessCredit(ctx context.Context, bz Business, sessionID string) (CreditEvent, error) {
	var request []byte
	var ref string
	var at time.Time
	err := b.L.Pool().QueryRow(ctx, `SELECT n.request, coalesce(v.customer_ref, ''), n.answered_at FROM nip_answers n
		LEFT JOIN virtual_accounts v ON v.nuban = n.request->>'to_nuban' AND v.business_id = $2
		WHERE n.session_id = $1 AND n.answer = 'credited' AND (v.customer_ref IS NOT NULL OR n.request->>'to_nuban' = $3)`,
		sessionID, bz.ID, bz.PoolNUBAN).Scan(&request, &ref, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return CreditEvent{}, fmt.Errorf("%w: %s", ErrUnknownCredit, sessionID)
	}
	if err != nil {
		return CreditEvent{}, fmt.Errorf("read credit %s: %w", sessionID, err)
	}
	var c NIPCredit
	if err := json.Unmarshal(request, &c); err != nil {
		return CreditEvent{}, fmt.Errorf("decode credit %s: %w", sessionID, err)
	}
	return creditEvent(c, ref, at), nil
}
