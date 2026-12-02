package server

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/evolutionlabs-core/beerus/internal/bank"
	"github.com/evolutionlabs-core/beerus/internal/clock"
	"github.com/evolutionlabs-core/beerus/internal/config"
	"github.com/evolutionlabs-core/beerus/internal/web"
	"github.com/evolutionlabs-core/beerus/internal/webhook"
)

const (
	webhookPoll       = 2 * time.Second
	webhookBatch      = 50
	webhookKeep       = 7 * 24 * time.Hour
	webhookKeepFailed = 30 * 24 * time.Hour
	webhookTimeout    = 10 * time.Second
	webhookIdle       = 90 * time.Second
	webhookReplyMax   = 1 << 16
	webhookUserAgent  = "Beerus-Business-Webhooks/1"
)

type Webhooks struct {
	books  func() *bank.Bank
	key    config.SigningKey
	client *http.Client
	clock  *clock.Clock
	log    *slog.Logger
}

func webhookHTTP() *http.Client {
	return &http.Client{Timeout: webhookTimeout, Transport: &http.Transport{IdleConnTimeout: webhookIdle}}
}

func (h *Webhooks) Run(ctx context.Context) {
	tick := time.NewTicker(webhookPoll)
	defer tick.Stop()
	for {
		if err := h.tick(ctx); err != nil && ctx.Err() == nil {
			h.log.Error("webhooks not sent", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (h *Webhooks) tick(ctx context.Context) error {
	b := h.books()
	if b == nil {
		return nil
	}
	now := h.clock.Real()
	due, err := b.DueWebhooks(ctx, now, webhookBatch)
	if err != nil {
		return err
	}
	for _, w := range due {
		status, errText := h.post(ctx, w)
		var next *time.Time
		if wait, retry := webhook.Retry(w.Attempts + 1); retry {
			at := h.clock.Real().Add(wait)
			next = &at
		}
		if err := b.RecordWebhook(ctx, w, status, errText, next); err != nil {
			return err
		}
	}
	return b.SweepWebhooks(ctx, now.Add(-webhookKeep), now.Add(-webhookKeepFailed))
}

func (h *Webhooks) post(ctx context.Context, w bank.Webhook) (int, string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL, bytes.NewReader(w.Body))
	if err != nil {
		return 0, err.Error()
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", webhookUserAgent)
	webhook.SetHeaders(req.Header, h.key.Private, w.ID, h.clock.Real().Unix(), w.Body)
	resp, err := h.client.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	if _, err := io.Copy(io.Discard, io.LimitReader(resp.Body, webhookReplyMax)); err != nil {
		return resp.StatusCode, fmt.Sprintf("read reply: %v", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return resp.StatusCode, fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	return resp.StatusCode, ""
}

func (s *Banking) HandleWebhooks(key config.SigningKey) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit, cursor, err := ListParams(r)
		if err != nil {
			s.Error(w, r, err)
			return
		}
		bk, err := s.bankBook(s.bankIDOf(r))
		if err != nil {
			s.Error(w, r, err)
			return
		}
		data, next, err := bk.Bank.Webhooks(r.Context(), limit, cursor)
		if err != nil {
			s.Error(w, r, err)
			return
		}
		web.WriteJSON(w, http.StatusOK, map[string]any{"data": data, "next_cursor": next, "public_key": key.PublicWH()})
	}
}

func (s *Banking) HandleReplayWebhook(w http.ResponseWriter, r *http.Request) {
	bk, err := s.bankBook(s.bankIDOf(r))
	if err != nil {
		s.Error(w, r, err)
		return
	}
	id := r.PathValue("webhook_id")
	if err := bk.Bank.ReplayWebhook(r.Context(), id, s.Clock.Real()); err != nil {
		s.Error(w, r, err)
		return
	}
	web.WriteJSON(w, http.StatusOK, map[string]string{"id": id, "status": bank.WebhookPending})
}
