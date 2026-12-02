package nibss

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/evolutionlabs-core/beerus/internal/clock"
)

var ErrSessions = errors.New("nip_sessions changed")

type BankNet struct {
	BankID string `json:"bank_id"`
	Net    int64  `json:"net_minor"`
}

func (s *Store) KeepSchedule(ctx context.Context, sessions int) error {
	if _, err := s.pool.Exec(ctx, `INSERT INTO nip_schedule (sessions) VALUES ($1) ON CONFLICT DO NOTHING`, sessions); err != nil {
		return fmt.Errorf("keep nip_schedule: %w", err)
	}
	var kept int
	if err := s.pool.QueryRow(ctx, `SELECT sessions FROM nip_schedule`).Scan(&kept); err != nil {
		return fmt.Errorf("read nip_schedule: %w", err)
	}
	if kept != sessions {
		noun := "sessions"
		if kept == 1 {
			noun = "session"
		}
		return fmt.Errorf("%w: NIBSS has settled with %d %s a day, so nip_sessions must stay %d", ErrSessions, kept, noun, kept)
	}
	return nil
}

func (s *Store) Settle(ctx context.Context, sched Schedule, now time.Time, adhoc bool, holds map[string]time.Time) ([]Settlement, error) {
	todo, err := s.Unposted(ctx)
	if err != nil {
		return nil, err
	}
	upTo := now
	if !adhoc {
		upTo = sched.Prev(now)
	}
	list, err := s.Unsettled(ctx, upTo)
	if err != nil {
		return nil, err
	}
	last, err := s.lastCutoff(ctx)
	if err != nil {
		return nil, err
	}
	groups := map[time.Time][]Session{}
	for _, x := range list {
		if heldAt(holds, x, now) {
			continue
		}
		c := upTo
		if !adhoc {
			if c = dueCutoff(sched, x, last, holds); c.After(upTo) {
				continue
			}
		}
		groups[c] = append(groups[c], x)
	}
	for _, c := range slices.SortedFunc(maps.Keys(groups), func(x, y time.Time) int { return x.Compare(y) }) {
		ids := make([]string, 0, len(groups[c]))
		for _, x := range groups[c] {
			ids = append(ids, x.ID)
		}
		key := sched.Key(c)
		if adhoc {
			key = "adhoc:" + c.In(clock.Lagos).Format(time.RFC3339Nano) + ":" + ids[0]
		}
		if err := s.MarkSettled(ctx, ids, key, c); err != nil {
			return nil, err
		}
		todo = append(todo, Settlement{Key: key, CutoffAt: c, Sessions: groups[c]})
	}
	return todo, nil
}

func heldAt(holds map[string]time.Time, x Session, now time.Time) bool {
	return holds[x.FromCode].After(now) || holds[x.ToCode].After(now)
}

func dueCutoff(sched Schedule, x Session, last time.Time, holds map[string]time.Time) time.Time {
	after := x.ResolvedAt.Add(-time.Nanosecond)
	for _, t := range []time.Time{last, holds[x.FromCode], holds[x.ToCode]} {
		if t.After(after) {
			after = t
		}
	}
	return sched.Next(after)
}

func (s *Store) lastCutoff(ctx context.Context) (time.Time, error) {
	var last *time.Time
	if err := s.pool.QueryRow(ctx, `SELECT max(cutoff_at) FROM settlement_sessions`).Scan(&last); err != nil {
		return time.Time{}, fmt.Errorf("read the last settlement cutoff: %w", err)
	}
	if last == nil {
		return time.Time{}, nil
	}
	return *last, nil
}

func (s *Store) PostedCount(ctx context.Context) (int, error) {
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM settlement_sessions WHERE posted_at IS NOT NULL`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count posted settlement sessions: %w", err)
	}
	return n, nil
}

func (x Settlement) Nets(bankByCode map[string]string) ([]BankNet, error) {
	nets := map[string]int64{}
	for _, s := range x.Sessions {
		from, to := bankByCode[s.FromCode], bankByCode[s.ToCode]
		if from == "" || to == "" {
			return nil, fmt.Errorf("settle %s: session %s is between %s and %s, and one of them is not in the directory", x.Key, s.ID, s.FromCode, s.ToCode)
		}
		var ok bool
		if nets[to], ok = addNet(nets[to], s.Amount); !ok {
			return nil, fmt.Errorf("settle %s: the net of %s is too large to add", x.Key, to)
		}
		if nets[from], ok = addNet(nets[from], -s.Amount); !ok {
			return nil, fmt.Errorf("settle %s: the net of %s is too large to add", x.Key, from)
		}
	}
	out := make([]BankNet, 0, len(nets))
	for _, id := range slices.Sorted(maps.Keys(nets)) {
		out = append(out, BankNet{BankID: id, Net: nets[id]})
	}
	return out, nil
}

func Moved(nets []BankNet) []BankNet {
	return slices.DeleteFunc(slices.Clone(nets), func(n BankNet) bool { return n.Net == 0 })
}

func addNet(a, b int64) (int64, bool) {
	if (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b) {
		return 0, false
	}
	return a + b, true
}
