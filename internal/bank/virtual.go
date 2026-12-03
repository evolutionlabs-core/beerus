package bank

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/evolutionlabs-core/beerus/internal/bank/ledger"
	"github.com/evolutionlabs-core/beerus/internal/nip"
)

const (
	virtualActive = "active"
	VirtualClosed = "closed"
)

var (
	ErrUnknownVirtualAccount = errors.New("bank: unknown virtual account")
	ErrCustomerRefTaken      = errors.New("bank: customer_ref is taken")
	ErrOpenVirtualAccounts   = errors.New("bank: open virtual accounts")
)

type VirtualAccount struct {
	CustomerRef   string     `json:"customer_ref"`
	AccountNumber string     `json:"account_number"`
	AccountName   string     `json:"account_name"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"created_at"`
	ClosedAt      *time.Time `json:"closed_at,omitempty"`
}

const virtualCols = `v.customer_ref, v.nuban, b.name || '/' || v.name, v.status, v.created_at, v.closed_at`

const virtualFrom = ` FROM virtual_accounts v JOIN businesses b ON b.id = v.business_id`

func scanVirtual(row pgx.Row) (VirtualAccount, error) {
	var v VirtualAccount
	err := row.Scan(&v.CustomerRef, &v.AccountNumber, &v.AccountName, &v.Status, &v.CreatedAt, &v.ClosedAt)
	return v, err
}

func (b *Bank) virtualAccount(ctx context.Context, business, ref string) (VirtualAccount, error) {
	v, err := scanVirtual(b.L.Pool().QueryRow(ctx, `SELECT `+virtualCols+virtualFrom+` WHERE v.business_id = $1 AND v.customer_ref = $2`, business, ref))
	if errors.Is(err, pgx.ErrNoRows) {
		return VirtualAccount{}, fmt.Errorf("%w: %s", ErrUnknownVirtualAccount, ref)
	}
	if err != nil {
		return VirtualAccount{}, fmt.Errorf("read virtual account %s: %w", ref, err)
	}
	return v, nil
}

func (b *Bank) AddVirtualAccount(ctx context.Context, business, ref, name string, at time.Time) (VirtualAccount, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return VirtualAccount{}, invalid("name is empty")
	case at.IsZero():
		return VirtualAccount{}, invalid("time is empty")
	}
	if err := b.priorVirtual(ctx, business, ref, name); !errors.Is(err, pgx.ErrNoRows) {
		if err != nil {
			return VirtualAccount{}, err
		}
		return b.virtualAccount(ctx, business, ref)
	}
	tx, err := b.L.Pool().Begin(ctx)
	if err != nil {
		return VirtualAccount{}, fmt.Errorf("begin add virtual account: %w", err)
	}
	defer tx.Rollback(ctx)
	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM businesses WHERE id = $1 FOR SHARE`, business).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) || status == BusinessRemoved {
		return VirtualAccount{}, fmt.Errorf("%w: %s", ErrUnknownBusiness, business)
	}
	if err != nil {
		return VirtualAccount{}, fmt.Errorf("lock business: %w", err)
	}
	nuban, err := b.nextNUBAN(ctx, tx)
	if err != nil {
		return VirtualAccount{}, err
	}
	ct, err := tx.Exec(ctx, `INSERT INTO virtual_accounts (business_id, customer_ref, nuban, name, created_at) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (business_id, customer_ref) DO NOTHING`, business, ref, nuban, name, at)
	if err != nil {
		return VirtualAccount{}, fmt.Errorf("insert virtual account: %w", err)
	}
	if ct.RowsAffected() == 1 {
		if err := tx.Commit(ctx); err != nil {
			return VirtualAccount{}, fmt.Errorf("commit add virtual account: %w", err)
		}
		return b.virtualAccount(ctx, business, ref)
	}
	if err := tx.Rollback(ctx); err != nil {
		return VirtualAccount{}, fmt.Errorf("roll back add virtual account: %w", err)
	}
	if err := b.priorVirtual(ctx, business, ref, name); err != nil {
		return VirtualAccount{}, err
	}
	return b.virtualAccount(ctx, business, ref)
}

func (b *Bank) priorVirtual(ctx context.Context, business, ref, name string) error {
	var prior string
	err := b.L.Pool().QueryRow(ctx, `SELECT name FROM virtual_accounts WHERE business_id = $1 AND customer_ref = $2`, business, ref).Scan(&prior)
	if errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err != nil {
		return fmt.Errorf("read virtual account %s: %w", ref, err)
	}
	if prior != name {
		return fmt.Errorf("%w: customer_ref %s already belongs to %s; use another customer_ref", ErrCustomerRefTaken, ref, prior)
	}
	return nil
}

func (b *Bank) CloseVirtualAccount(ctx context.Context, business, ref string, at time.Time) error {
	if at.IsZero() {
		return invalid("time is empty")
	}
	ct, err := b.L.Pool().Exec(ctx, `UPDATE virtual_accounts SET status = $3, closed_at = $4 WHERE business_id = $1 AND customer_ref = $2 AND status = $5`,
		business, ref, VirtualClosed, at, virtualActive)
	if err != nil {
		return fmt.Errorf("close virtual account %s: %w", ref, err)
	}
	if ct.RowsAffected() == 1 {
		return nil
	}
	_, err = b.virtualAccount(ctx, business, ref)
	return err
}

func (b *Bank) virtualName(ctx context.Context, nuban string) (string, error) {
	var name, status string
	err := b.L.Pool().QueryRow(ctx, `SELECT b.name || '/' || v.name, v.status`+virtualFrom+` WHERE v.nuban = $1`, nuban).Scan(&name, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("name enquiry %s: %w", nuban, nip.ErrNoRecord)
	}
	if err != nil {
		return "", fmt.Errorf("name enquiry %s: %w", nuban, err)
	}
	if status == VirtualClosed {
		return "", fmt.Errorf("name enquiry %s: account is closed: %w", nuban, nip.ErrInvalidAccount)
	}
	return name, nil
}

type creditDest struct {
	nuban       string
	business    string
	customerRef string
}

func (b *Bank) creditTarget(ctx context.Context, tx pgx.Tx, nuban string) (creditDest, error) {
	d := creditDest{nuban: nuban}
	var status string
	err := tx.QueryRow(ctx, `SELECT a.nuban, v.status, v.business_id, v.customer_ref FROM virtual_accounts v JOIN businesses b ON b.id = v.business_id JOIN gl_accounts a ON a.id = b.pool_account_id
		WHERE v.nuban = $1 AND NOT EXISTS (SELECT 1 FROM gl_accounts g WHERE g.nuban = $1) FOR SHARE OF v`, nuban).Scan(&d.nuban, &status, &d.business, &d.customerRef)
	if err == nil && status == VirtualClosed {
		return creditDest{}, fmt.Errorf("virtual account %s: %w", nuban, ledger.ErrAccountClosed)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		if err != nil {
			return creditDest{}, fmt.Errorf("find virtual account %s: %w", nuban, err)
		}
		return d, nil
	}
	err = tx.QueryRow(ctx, `SELECT b.id FROM businesses b JOIN gl_accounts a ON a.id = b.pool_account_id WHERE a.nuban = $1`, nuban).Scan(&d.business)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return creditDest{}, fmt.Errorf("find pool account %s: %w", nuban, err)
	}
	return d, nil
}
