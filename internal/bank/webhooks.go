package bank

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/evolutionlabs-core/beerus/internal/nip"
)

const (
	eventCredited  = "transfer.credited"
	eventSucceeded = "transfer.succeeded"
	eventFailed    = "transfer.failed"

	WebhookPending   = "pending"
	webhookDelivered = "delivered"
	webhookFailed    = "failed"

	businessSendPrefix = "biz:"
	sendKeyPrefix      = "k:"
)

var ErrUnknownWebhook = errors.New("bank: unknown webhook")

type Webhook struct {
	ID         string          `json:"id"`
	BusinessID string          `json:"business_id"`
	Event      string          `json:"event"`
	Body       json.RawMessage `json:"body"`
	Status     string          `json:"status"`
	Attempts   int             `json:"attempts"`
	LastStatus int             `json:"last_status"`
	LastError  string          `json:"last_error"`
	NextAt     time.Time       `json:"next_at"`
	CreatedAt  time.Time       `json:"created_at"`
	URL        string          `json:"-"`
}

type party struct {
	Name          string `json:"name"`
	AccountNumber string `json:"account_number"`
	BankCode      string `json:"bank_code"`
	BankName      string `json:"bank_name"`
}

type CreditEvent struct {
	Event         string    `json:"event"`
	SessionID     string    `json:"session_id"`
	AccountNumber string    `json:"account_number"`
	CustomerRef   string    `json:"customer_ref,omitempty"`
	Amount        int64     `json:"amount_minor"`
	Narration     string    `json:"narration"`
	From          party     `json:"from"`
	CreditedAt    time.Time `json:"credited_at"`
}

type sendEvent struct {
	Event        string    `json:"event"`
	Reference    string    `json:"reference"`
	SessionID    string    `json:"session_id"`
	ResponseCode string    `json:"response_code"`
	FinishedAt   time.Time `json:"finished_at"`
}

func SendKey(key string) string {
	return sendKeyPrefix + key
}

func BusinessSendKey(business, ref string) string {
	return businessSendPrefix + business + ":" + ref
}

func enqueue(ctx context.Context, tx pgx.Tx, business, id, event string, body any, at time.Time) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode webhook %s: %w", id, err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO business_webhooks (id, business_id, event, body, next_at, created_at)
		SELECT $1, id, $3, $4, $5, $5 FROM businesses WHERE id = $2 AND status = 'active' AND webhook_url IS NOT NULL ON CONFLICT (id) DO NOTHING`,
		id, business, event, raw, at); err != nil {
		return fmt.Errorf("queue webhook %s: %w", id, err)
	}
	return nil
}

func enqueueCredit(ctx context.Context, tx pgx.Tx, d creditDest, c NIPCredit, at time.Time) error {
	return enqueue(ctx, tx, d.business, eventCredited+":"+c.SessionID, eventCredited, creditEvent(c, d.customerRef, at), at)
}

func creditEvent(c NIPCredit, ref string, at time.Time) CreditEvent {
	return CreditEvent{Event: eventCredited, SessionID: c.SessionID, AccountNumber: c.ToNUBAN, CustomerRef: ref, Amount: c.Amount, Narration: c.Narration,
		From: party{Name: c.FromName, AccountNumber: c.FromNUBAN, BankCode: c.FromCode, BankName: c.FromBankName}, CreditedAt: at}
}

func enqueueSendResult(ctx context.Context, tx pgx.Tx, sessionID, code string, at time.Time) error {
	prefix := clientKey("send_nip", SendKey(businessSendPrefix))
	var key string
	err := tx.QueryRow(ctx, `SELECT idempotency_key FROM journal_entries WHERE session_id = $1 AND idempotency_key LIKE $2 || '%' ORDER BY id LIMIT 1`, sessionID, prefix).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find business send %s: %w", sessionID, err)
	}
	business, ref, ok := strings.Cut(strings.TrimPrefix(key, prefix), ":")
	if !ok {
		return fmt.Errorf("business send %s has a malformed key", sessionID)
	}
	event := eventFailed
	if code == nip.OK {
		event = eventSucceeded
	}
	body := sendEvent{Event: event, Reference: ref, SessionID: sessionID, ResponseCode: code, FinishedAt: at}
	return enqueue(ctx, tx, business, event+":"+business+":"+ref, event, body, at)
}

const webhookCols = `w.id, w.business_id, w.event, w.body, w.status, w.attempts, w.last_status, w.last_error, w.next_at, w.created_at, coalesce(b.webhook_url, '')`

const webhookFrom = ` FROM business_webhooks w JOIN businesses b ON b.id = w.business_id`

func scanWebhook(row pgx.Row) (Webhook, error) {
	var w Webhook
	err := row.Scan(&w.ID, &w.BusinessID, &w.Event, &w.Body, &w.Status, &w.Attempts, &w.LastStatus, &w.LastError, &w.NextAt, &w.CreatedAt, &w.URL)
	return w, err
}

func (b *Bank) Webhooks(ctx context.Context, limit int, cursor string) ([]Webhook, string, error) {
	if err := checkLimit(limit); err != nil {
		return nil, "", err
	}
	pool := b.L.Pool()
	before := int64(0)
	if cursor != "" {
		err := pool.QueryRow(ctx, `SELECT seq FROM business_webhooks WHERE id = $1`, cursor).Scan(&before)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", fmt.Errorf("%w: %q", ErrBadCursor, cursor)
		}
		if err != nil {
			return nil, "", fmt.Errorf("read cursor: %w", err)
		}
	}
	rows, err := pool.Query(ctx, `SELECT `+webhookCols+webhookFrom+` WHERE ($1 = 0 OR w.seq < $1) ORDER BY w.seq DESC LIMIT $2`, before, limit+1)
	if err != nil {
		return nil, "", fmt.Errorf("list webhooks: %w", err)
	}
	return collectWebhooks(rows, limit)
}

func collectWebhooks(rows pgx.Rows, limit int) ([]Webhook, string, error) {
	defer rows.Close()
	out := []Webhook{}
	for rows.Next() {
		w, err := scanWebhook(rows)
		if err != nil {
			return nil, "", fmt.Errorf("scan webhook: %w", err)
		}
		out = append(out, w)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("list webhooks: %w", err)
	}
	if limit > 0 && len(out) > limit {
		return out[:limit], out[limit-1].ID, nil
	}
	return out, "", nil
}

func (b *Bank) DueWebhooks(ctx context.Context, at time.Time, limit int) ([]Webhook, error) {
	rows, err := b.L.Pool().Query(ctx, `SELECT `+webhookCols+webhookFrom+` WHERE w.status = $1 AND w.next_at <= $2 AND b.status = $4 AND b.webhook_url IS NOT NULL ORDER BY w.next_at, w.id LIMIT $3`, WebhookPending, at, limit, BusinessActive)
	if err != nil {
		return nil, fmt.Errorf("list due webhooks: %w", err)
	}
	out, _, err := collectWebhooks(rows, 0)
	return out, err
}

func (b *Bank) RecordWebhook(ctx context.Context, w Webhook, status int, errText string, next *time.Time) error {
	state := webhookDelivered
	switch {
	case status >= 200 && status < 300:
		errText = ""
	case next == nil:
		state = webhookFailed
	default:
		state = WebhookPending
	}
	at := w.NextAt
	if next != nil {
		at = *next
	}
	if _, err := b.L.Pool().Exec(ctx, `UPDATE business_webhooks SET status = $3, attempts = attempts + 1, last_status = $4, last_error = $5, next_at = $6
		WHERE id = $1 AND attempts = $2`, w.ID, w.Attempts, state, status, errText, at); err != nil {
		return fmt.Errorf("record webhook %s: %w", w.ID, err)
	}
	return nil
}

func (b *Bank) ReplayWebhook(ctx context.Context, id string, at time.Time) error {
	ct, err := b.L.Pool().Exec(ctx, `UPDATE business_webhooks SET status = $2, attempts = 0, next_at = $3 WHERE id = $1`, id, WebhookPending, at)
	if err != nil {
		return fmt.Errorf("replay webhook %s: %w", id, err)
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("%w: %s", ErrUnknownWebhook, id)
	}
	return nil
}

func (b *Bank) SweepWebhooks(ctx context.Context, delivered, failed time.Time) error {
	if _, err := b.L.Pool().Exec(ctx, `DELETE FROM business_webhooks WHERE (status = $1 AND next_at < $2) OR (status = $3 AND next_at < $4)`, webhookDelivered, delivered, webhookFailed, failed); err != nil {
		return fmt.Errorf("sweep webhooks: %w", err)
	}
	return nil
}
