package bank

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/evolutionlabs-core/beerus/internal/bank/ledger"
	"github.com/evolutionlabs-core/beerus/internal/world"
)

const (
	BusinessActive  = "active"
	BusinessRemoved = "removed"
)

var (
	ErrUnknownBusiness = errors.New("bank: unknown business")
	ErrBusinessAdded   = errors.New("bank: business already added")
	ErrUnknownTransfer = errors.New("bank: unknown transfer")
)

type Business struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	PoolNUBAN  string     `json:"pool_nuban"`
	WebhookURL string     `json:"webhook_url,omitempty"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"created_at"`
	RemovedAt  *time.Time `json:"removed_at,omitempty"`
}

const businessCols = `b.id, b.name, a.nuban, coalesce(b.webhook_url, ''), b.status, b.created_at, b.removed_at`

const businessFrom = ` FROM businesses b JOIN gl_accounts a ON a.id = b.pool_account_id`

func scanBusiness(row pgx.Row) (Business, error) {
	var bz Business
	err := row.Scan(&bz.ID, &bz.Name, &bz.PoolNUBAN, &bz.WebhookURL, &bz.Status, &bz.CreatedAt, &bz.RemovedAt)
	return bz, err
}

func (b *Bank) priorBusiness(ctx context.Context, key, name, webhookURL string) error {
	bz, err := scanBusiness(b.L.Pool().QueryRow(ctx, `SELECT `+businessCols+businessFrom+` WHERE b.idempotency_key = $1`, key))
	if errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err != nil {
		return fmt.Errorf("read business: %w", err)
	}
	if bz.Name != name || bz.WebhookURL != webhookURL {
		return fmt.Errorf("add business %s: %w", bz.ID, ledger.ErrIdempotency)
	}
	return fmt.Errorf("%w: %s; run beerus business rekey %s for a new key", ErrBusinessAdded, bz.ID, bz.ID)
}

func (b *Bank) AddBusiness(ctx context.Context, key, name, webhookURL, keyHash string, at time.Time) (Business, error) {
	name = strings.TrimSpace(name)
	switch {
	case key == "":
		return Business{}, invalid("idempotency key is empty")
	case name == "":
		return Business{}, invalid("name is empty")
	case keyHash == "":
		return Business{}, invalid("key hash is empty")
	case at.IsZero():
		return Business{}, invalid("time is empty")
	}
	if _, err := world.NormaliseBankCode(b.P.NUBANCode); err != nil {
		return Business{}, fmt.Errorf("add business: %w", err)
	}
	if err := b.priorBusiness(ctx, key, name, webhookURL); !errors.Is(err, pgx.ErrNoRows) {
		return Business{}, err
	}
	pool := b.L.Pool()
	tx, err := pool.Begin(ctx)
	if err != nil {
		return Business{}, fmt.Errorf("begin add business: %w", err)
	}
	defer tx.Rollback(ctx)
	id := world.ID("biz", b.P.ID, key)
	account, err := b.insertAccount(ctx, tx, name, ProductCurrent, id, PoolKYCTier)
	if err != nil {
		return Business{}, err
	}
	ct, err := tx.Exec(ctx, `INSERT INTO businesses (id, idempotency_key, name, webhook_url, key_sha256, pool_account_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (idempotency_key) DO NOTHING`, id, key, name, nullable(webhookURL), keyHash, account, at)
	if err != nil {
		return Business{}, fmt.Errorf("insert business: %w", err)
	}
	if ct.RowsAffected() == 0 {
		if err := tx.Rollback(ctx); err != nil {
			return Business{}, fmt.Errorf("roll back add business: %w", err)
		}
		return Business{}, b.priorBusiness(ctx, key, name, webhookURL)
	}
	bz, err := scanBusiness(tx.QueryRow(ctx, `SELECT `+businessCols+businessFrom+` WHERE b.id = $1`, id))
	if err != nil {
		return Business{}, fmt.Errorf("read business: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Business{}, fmt.Errorf("commit add business: %w", err)
	}
	return bz, nil
}

func (b *Bank) Businesses(ctx context.Context, status string, limit int, cursor string) ([]Business, string, error) {
	if err := checkLimit(limit); err != nil {
		return nil, "", err
	}
	if status != "" && status != BusinessActive && status != BusinessRemoved {
		return nil, "", invalid("status %q must be %s or %s", status, BusinessActive, BusinessRemoved)
	}
	pool := b.L.Pool()
	after := int64(0)
	if cursor != "" {
		err := pool.QueryRow(ctx, `SELECT seq FROM businesses WHERE id = $1`, cursor).Scan(&after)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", fmt.Errorf("%w: %q", ErrBadCursor, cursor)
		}
		if err != nil {
			return nil, "", fmt.Errorf("read cursor: %w", err)
		}
	}
	rows, err := pool.Query(ctx, `SELECT `+businessCols+businessFrom+` WHERE b.seq > $1 AND ($2 = '' OR b.status = $2) ORDER BY b.seq LIMIT $3`, after, status, limit+1)
	if err != nil {
		return nil, "", fmt.Errorf("list businesses: %w", err)
	}
	defer rows.Close()
	out := []Business{}
	for rows.Next() {
		bz, err := scanBusiness(rows)
		if err != nil {
			return nil, "", fmt.Errorf("scan business: %w", err)
		}
		out = append(out, bz)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("list businesses: %w", err)
	}
	if len(out) > limit {
		return out[:limit], out[limit-1].ID, nil
	}
	return out, "", nil
}

func (b *Bank) BusinessByKey(ctx context.Context, keyHash string) (Business, error) {
	bz, err := scanBusiness(b.L.Pool().QueryRow(ctx, `SELECT `+businessCols+businessFrom+` WHERE b.key_sha256 = $1 AND b.status = $2`, keyHash, BusinessActive))
	if errors.Is(err, pgx.ErrNoRows) {
		return Business{}, ErrUnknownBusiness
	}
	if err != nil {
		return Business{}, fmt.Errorf("find business by key: %w", err)
	}
	return bz, nil
}

func (b *Bank) RekeyBusiness(ctx context.Context, id, keyHash string) error {
	if keyHash == "" {
		return invalid("key hash is empty")
	}
	ct, err := b.L.Pool().Exec(ctx, `UPDATE businesses SET key_sha256 = $2 WHERE id = $1 AND status = $3`, id, keyHash, BusinessActive)
	if err != nil {
		return fmt.Errorf("rekey business: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("%w: %s", ErrUnknownBusiness, id)
	}
	return nil
}

func (b *Bank) RemoveBusiness(ctx context.Context, id string, at time.Time) error {
	if at.IsZero() {
		return invalid("time is empty")
	}
	tx, err := b.L.Pool().Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin remove business: %w", err)
	}
	defer tx.Rollback(ctx)
	var status, nuban string
	var account int64
	err = tx.QueryRow(ctx, `SELECT b.status, b.pool_account_id, a.nuban`+businessFrom+` WHERE b.id = $1 FOR UPDATE OF b, a`, id).Scan(&status, &account, &nuban)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: %s", ErrUnknownBusiness, id)
	}
	if err != nil {
		return fmt.Errorf("lock business: %w", err)
	}
	if status == BusinessRemoved {
		return nil
	}
	var open int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM virtual_accounts WHERE business_id = $1 AND status = $2`, id, virtualActive).Scan(&open); err != nil {
		return fmt.Errorf("count virtual accounts: %w", err)
	}
	if open > 0 {
		return fmt.Errorf("%w: business %s still has %s; close them first", ErrOpenVirtualAccounts, id, plural(open, "open virtual account", "open virtual accounts"))
	}
	var balance int64
	if err := tx.QueryRow(ctx, `SELECT ledger FROM balances WHERE account_id = $1 FOR UPDATE`, account).Scan(&balance); err != nil {
		return fmt.Errorf("read balance: %w", err)
	}
	if balance != 0 {
		return fmt.Errorf("%w: pool account %s holds %s; move it out first", ErrBalanceNotZero, nuban, naira(balance))
	}
	if _, err := tx.Exec(ctx, `UPDATE gl_accounts SET status = 'closed', closed_at = $2 WHERE id = $1`, account, at); err != nil {
		return fmt.Errorf("close pool account: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE businesses SET status = $2, removed_at = $3 WHERE id = $1`, id, BusinessRemoved, at); err != nil {
		return fmt.Errorf("remove business: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit remove business: %w", err)
	}
	return nil
}

type BusinessTransfer struct {
	Reference string
	ToBank    string
	ToNUBAN   string
	Amount    int64
	Narration string
}

type ClaimedTransfer struct {
	BusinessTransfer
	RefusedCode string
}

func (b *Bank) ClaimReference(ctx context.Context, business string, t BusinessTransfer, at time.Time) error {
	ct, err := b.L.Pool().Exec(ctx, `INSERT INTO business_transfers (business_id, reference, to_bank, to_nuban, amount_minor, narration, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (business_id, reference) DO NOTHING`, business, t.Reference, t.ToBank, t.ToNUBAN, t.Amount, t.Narration, at)
	if err != nil {
		return fmt.Errorf("claim reference %s: %w", t.Reference, err)
	}
	if ct.RowsAffected() == 1 {
		return nil
	}
	prior, err := b.BusinessTransfer(ctx, business, t.Reference)
	if err != nil {
		return err
	}
	if prior.BusinessTransfer != t {
		return fmt.Errorf("reference %s: %w", t.Reference, ledger.ErrIdempotency)
	}
	return nil
}

func (b *Bank) BusinessTransfer(ctx context.Context, business, reference string) (ClaimedTransfer, error) {
	t := ClaimedTransfer{BusinessTransfer: BusinessTransfer{Reference: reference}}
	err := b.L.Pool().QueryRow(ctx, `SELECT to_bank, to_nuban, amount_minor, narration, coalesce(refused_code, '') FROM business_transfers WHERE business_id = $1 AND reference = $2`,
		business, reference).Scan(&t.ToBank, &t.ToNUBAN, &t.Amount, &t.Narration, &t.RefusedCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return ClaimedTransfer{}, ErrUnknownTransfer
	}
	if err != nil {
		return ClaimedTransfer{}, fmt.Errorf("read transfer %s: %w", reference, err)
	}
	return t, nil
}

func (b *Bank) RefuseTransfer(ctx context.Context, business, reference, code string) error {
	if code == "" {
		return invalid("refusal code is empty")
	}
	if _, err := b.L.Pool().Exec(ctx, `UPDATE business_transfers SET refused_code = $3 WHERE business_id = $1 AND reference = $2`, business, reference, code); err != nil {
		return fmt.Errorf("refuse transfer %s: %w", reference, err)
	}
	return nil
}
