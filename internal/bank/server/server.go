package server

import (
	"context"
	"github.com/evolutionlabs-core/beerus/internal/control"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/evolutionlabs-core/beerus/internal/bank"
	"github.com/evolutionlabs-core/beerus/internal/charges"
	"github.com/evolutionlabs-core/beerus/internal/clock"
	"github.com/evolutionlabs-core/beerus/internal/config"
	"github.com/evolutionlabs-core/beerus/internal/web"
)

const sweepEvery = time.Minute

type Server struct {
	id        string
	dir       string
	signing   config.SigningKey
	hooks     *Webhooks
	coreURL   string
	nibssPort int
	cbnPort   int
	link      control.Link
	log       *slog.Logger
	clock     *clock.Clock
	fees      *charges.Schedule
	books     atomic.Pointer[bank.Bank]
	banking   *Banking
	sender    *Sender
	idem      web.Idempotency
	faults    control.Faults
	phaseGen  atomic.Int64
	stale     atomic.Bool

	lifeMu sync.Mutex
	phase  string
	reason string
	steps  []control.Step

	mu      sync.Mutex
	bank    config.Bank
	worldID string
	replays map[string]*web.Record
	swept   time.Time

	reg                 *RegistryCache
	problems            []string
	settlementProblems  []string
	settlementCheckedAt *time.Time
	checkRequests       chan struct{}

	dirMu      sync.Mutex
	dirBanks   []*config.Bank
	dirAt      time.Time
	dirClient  *http.Client
	cbnClient  *http.Client
	dirRefresh refresher
}

type Config struct {
	Dir       string
	Bank      config.Bank
	Books     *bank.Bank
	Fees      *charges.Schedule
	NIBSSPort int
	CBNPort   int
	CoreURL   string
	Link      control.Link
	Log       *slog.Logger
	Clock     *clock.Clock
	SetupKey  uint64
	Phase     string
	Steps     []control.Step
	Signing   config.SigningKey
}

func New(c Config) *Server {
	s := &Server{
		id:        c.Bank.ID,
		dir:       c.Dir,
		coreURL:   c.CoreURL,
		nibssPort: c.NIBSSPort,
		cbnPort:   c.CBNPort,
		link:      c.Link,
		log:       c.Log,
		clock:     c.Clock,
		fees:      c.Fees,
		phase:     c.Phase,
		steps:     slices.Clone(c.Steps),
		bank:      c.Bank,
		worldID:   web.NewID("wld"),
		replays:   map[string]*web.Record{},

		checkRequests: make(chan struct{}, 1),
		dirClient:     NIBSSHTTP(),
		cbnClient:     CBNHTTP(c.Link.Remote()),
	}
	if c.Books != nil {
		s.books.Store(c.Books)
	}
	s.reg = NewRegistryCache(s.id, c.Clock, c.Log, s.fetchRegistry)
	s.banking = &Banking{Src: s, Clock: c.Clock, Log: c.Log, ID: s.id}
	s.sender = NewSender(SenderConfig{
		Own:      s.Bank,
		Books:    s.books.Load,
		Fees:     c.Fees,
		Clock:    c.Clock,
		Log:      c.Log,
		SetupKey: c.SetupKey,
		Phase:    s.phaseOf,
		Lookup:   s.Lookup,
		Refresh:  s.RefreshBanks,
		NIBSS:    s.NIBSS,
	})
	s.signing = c.Signing
	s.hooks = &Webhooks{books: s.books.Load, key: c.Signing, client: webhookHTTP(), clock: c.Clock, log: c.Log}
	return s
}

func (s *Server) Webhooks() *Webhooks {
	return s.hooks
}

func (s *Server) ID() string {
	return s.id
}

func (s *Server) Banking() *Banking {
	return s.banking
}

func (s *Server) Sender() *Sender {
	return s.sender
}

func (s *Server) SetBooks(b *bank.Bank) {
	s.books.Store(b)
}

func (s *Server) Provision(steps []control.Step, running, reason string) {
	s.lifeMu.Lock()
	defer s.lifeMu.Unlock()
	s.steps = slices.Clone(steps)
	if s.phase != config.PhaseProvisioning {
		return
	}
	if slices.ContainsFunc(steps, func(st control.Step) bool { return !st.Done }) {
		s.reason = reason
		return
	}
	s.phase, s.reason = running, ""
}

func (s *Server) Bank() config.Bank {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bank
}

func (s *Server) Phase() (string, string) {
	s.lifeMu.Lock()
	defer s.lifeMu.Unlock()
	return s.phase, s.reason
}

func (s *Server) phaseOf(id string) string {
	if id != s.id {
		return config.PhaseActive
	}
	phase, _ := s.Phase()
	return phase
}

func (s *Server) WorldID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.worldID
}

func (s *Server) TakeStale() bool {
	return s.stale.Swap(false)
}

func (s *Server) MarkStale() {
	s.stale.Store(true)
}

func (s *Server) Refusing(id string) bool {
	if s.phaseOf(id) == config.PhaseSuspended {
		return true
	}
	return id == s.id && s.faults.Down(s.clock.Now())
}

func (s *Server) TakeFault(id, kind string) (string, bool) {
	if id != s.id {
		return "", false
	}
	return s.faults.Take(kind)
}

func (s *Server) Sweep() {
	real := s.clock.Real()
	s.mu.Lock()
	defer s.mu.Unlock()
	if real.Sub(s.swept) < sweepEvery {
		return
	}
	s.swept = real
	for k, rec := range s.replays {
		if real.Sub(rec.CreatedReal) > web.IdempotencyTTL {
			delete(s.replays, k)
		}
	}
	s.faults.Prune(s.clock.Now())
}

func (s *Server) Book(id string) (Book, error) {
	if id != s.id {
		return Book{}, ErrBankNotFound
	}
	phase, _ := s.Phase()
	b := s.Bank()
	return Book{Name: b.Name, Phase: phase, BusinessURL: b.BusinessURL(), Bank: s.books.Load(), Enrol: s.Enrol, Send: s.sender}, nil
}

func (s *Server) Empty() bool {
	return false
}

func (s *Server) Lookup(id string) *config.Bank {
	if id == s.id {
		own := s.Bank()
		return &own
	}
	for _, b := range s.Directory() {
		if b.ID == id {
			return b
		}
	}
	return nil
}

func (s *Server) Quote(ctx context.Context, req control.TransferRequest) (control.TransferResult, error) {
	return s.sender.Quote(ctx, req)
}

func (s *Server) Transfer(ctx context.Context, req control.TransferRequest) (control.TransferResult, error) {
	return s.sender.Transfer(ctx, req)
}
