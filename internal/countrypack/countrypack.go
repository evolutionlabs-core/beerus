package countrypack

import (
	_ "embed"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/evolutionlabs-core/beerus/internal/world"
)

//go:embed ng.yaml
var ng []byte

type Day struct {
	Name  string `yaml:"name"`
	Month int    `yaml:"month"`
	Day   int    `yaml:"day"`
}

type Fixed struct {
	Days   []Day  `yaml:"days"`
	Source string `yaml:"source"`
}

type CodeTier struct {
	First       int    `yaml:"first"`
	Last        int    `yaml:"last"`
	NUBANPrefix string `yaml:"nuban_prefix"`
	NUBANDigits int    `yaml:"nuban_digits"`
	NIPPrefix   string `yaml:"nip_prefix"`
	NIPDigits   int    `yaml:"nip_digits"`
}

func (t CodeTier) NIP(n int) string {
	return fmt.Sprintf("%s%0*d", t.NIPPrefix, t.NIPDigits, n)
}

func (t CodeTier) NUBAN(n int) string {
	return fmt.Sprintf("%s%0*d", t.NUBANPrefix, t.NUBANDigits, n)
}

type BankCodes struct {
	Categories map[string][]CodeTier `yaml:",inline"`
	Source     string                `yaml:"source"`
}

type Phone struct {
	CallingCode string `yaml:"calling_code"`
	TrunkPrefix string `yaml:"trunk_prefix"`
	Source      string `yaml:"source"`
}

type DepositInsurance struct {
	Limits      map[string]int64  `yaml:"limits_minor"`
	BankTypes   map[string]string `yaml:"bank_types"`
	Placeholder string            `yaml:"placeholder"`
	Source      string            `yaml:"source"`
}

func (d DepositInsurance) check() error {
	if d.Source == "" {
		return fmt.Errorf("deposit_insurance has no source")
	}
	if len(d.BankTypes) == 0 {
		return fmt.Errorf("deposit_insurance has no bank_types")
	}
	for typ, class := range d.BankTypes {
		if d.Limits[class] <= 0 {
			return fmt.Errorf("deposit_insurance: bank type %s maps to %q, which has no limit above zero", typ, class)
		}
	}
	return nil
}

func (d DepositInsurance) Limit(bankType string) (int64, error) {
	class, ok := d.BankTypes[bankType]
	if !ok {
		return 0, fmt.Errorf("deposit insurance has no limit for bank type %q", bankType)
	}
	return d.Limits[class], nil
}

type KYCTier struct {
	Tier         int   `yaml:"tier"`
	DailyOutflow int64 `yaml:"daily_outflow_minor"`
	MaxBalance   int64 `yaml:"max_balance_minor"`
}

type KYCTiers struct {
	Tiers       []KYCTier `yaml:"tiers"`
	Placeholder string    `yaml:"placeholder"`
	Source      string    `yaml:"source"`
}

func (k KYCTiers) check() error {
	if k.Source == "" {
		return fmt.Errorf("kyc_tiers has no source")
	}
	if len(k.Tiers) == 0 {
		return fmt.Errorf("kyc_tiers has no tiers")
	}
	for i, t := range k.Tiers {
		if t.Tier != i+1 {
			return fmt.Errorf("kyc_tiers entry %d is tier %d; number the tiers 1, 2, 3 in order", i+1, t.Tier)
		}
		if t.DailyOutflow <= 0 {
			return fmt.Errorf("kyc_tiers tier %d needs daily_outflow_minor above zero", t.Tier)
		}
		if t.MaxBalance < 0 {
			return fmt.Errorf("kyc_tiers tier %d has max_balance_minor %d; use zero or more, zero for no cap", t.Tier, t.MaxBalance)
		}
	}
	return nil
}

type Band struct {
	UpTo int64 `yaml:"up_to_minor"`
	Fee  int64 `yaml:"fee_minor"`
}

type NIPFees struct {
	Bands  []Band `yaml:"bands"`
	Source string `yaml:"source"`
}

type Stamp struct {
	Threshold int64  `yaml:"threshold_minor"`
	Amount    int64  `yaml:"amount_minor"`
	Source    string `yaml:"source"`
}

type Figure struct {
	Value  int64  `yaml:"value"`
	Source string `yaml:"source"`
}

type Fees struct {
	NIP                NIPFees `yaml:"nip"`
	StampDuty          Stamp   `yaml:"stamp_duty"`
	VATRateBasisPoints Figure  `yaml:"vat_rate_basis_points"`
}

type Link struct {
	HistoryDays int    `yaml:"history_days"`
	Source      string `yaml:"source"`
}

type Pack struct {
	Country string `yaml:"country"`
	Version string `yaml:"version"`
	Fixed   Fixed  `yaml:"fixed"`

	BankCodes        BankCodes        `yaml:"bank_codes"`
	Phone            Phone            `yaml:"phone"`
	DepositInsurance DepositInsurance `yaml:"deposit_insurance"`
	KYCTiers         KYCTiers         `yaml:"kyc_tiers"`
	Fees             Fees             `yaml:"fees"`
	Link             Link             `yaml:"link"`
}

func Nigeria() (*Pack, error) {
	var p Pack
	if err := yaml.Unmarshal(ng, &p); err != nil {
		return nil, fmt.Errorf("country pack NG: %w", err)
	}
	if p.Version == "" {
		return nil, fmt.Errorf("country pack NG: no version")
	}
	if err := p.BankCodes.check(p.DepositInsurance.BankTypes); err != nil {
		return nil, fmt.Errorf("country pack NG: %w", err)
	}
	if p.Phone.CallingCode == "" || p.Phone.TrunkPrefix == "" || p.Phone.Source == "" {
		return nil, fmt.Errorf("country pack NG: phone needs calling_code, trunk_prefix and source")
	}
	if err := p.DepositInsurance.check(); err != nil {
		return nil, fmt.Errorf("country pack NG: %w", err)
	}
	if err := p.Fees.check(); err != nil {
		return nil, fmt.Errorf("country pack NG: %w", err)
	}
	if err := p.KYCTiers.check(); err != nil {
		return nil, fmt.Errorf("country pack NG: %w", err)
	}
	if p.Link.HistoryDays <= 0 || p.Link.Source == "" {
		return nil, fmt.Errorf("country pack NG: link needs history_days above zero and a source")
	}
	return &p, nil
}

const nipCodeLength = 6

const maxFeeMinor = math.MaxInt64 / 4

func (f Fees) check() error {
	if err := f.NIP.check(); err != nil {
		return fmt.Errorf("fees.nip: %w", err)
	}
	if err := f.StampDuty.check(); err != nil {
		return fmt.Errorf("fees.stamp_duty: %w", err)
	}
	if f.VATRateBasisPoints.Value < 0 || f.VATRateBasisPoints.Value > 10000 {
		return fmt.Errorf("fees.vat_rate_basis_points must be from 0 to 10000, not %d", f.VATRateBasisPoints.Value)
	}
	if f.VATRateBasisPoints.Source == "" {
		return fmt.Errorf("fees.vat_rate_basis_points has no source")
	}
	return nil
}

func (r NIPFees) check() error {
	if r.Source == "" {
		return fmt.Errorf("no source")
	}
	if len(r.Bands) == 0 {
		return fmt.Errorf("needs at least one band")
	}
	last := len(r.Bands) - 1
	var prev int64
	for i, b := range r.Bands {
		if b.Fee < 0 || b.Fee > maxFeeMinor {
			return fmt.Errorf("band %d fee_minor must be from 0 to %d, not %d", i, int64(maxFeeMinor), b.Fee)
		}
		if i == last {
			if b.UpTo != 0 {
				return fmt.Errorf("the last band must have no up_to_minor, not %d", b.UpTo)
			}
			continue
		}
		if b.UpTo <= prev {
			return fmt.Errorf("band %d up_to_minor %d must be above %d", i, b.UpTo, prev)
		}
		prev = b.UpTo
	}
	return nil
}

func (l Stamp) check() error {
	if l.Source == "" {
		return fmt.Errorf("no source")
	}
	if l.Threshold < 0 || l.Amount < 0 || l.Amount > maxFeeMinor {
		return fmt.Errorf("threshold_minor and amount_minor must not be negative, and amount_minor must be at most %d", int64(maxFeeMinor))
	}
	return nil
}

func (c BankCodes) check(bankTypes map[string]string) error {
	if c.Source == "" {
		return fmt.Errorf("bank_codes has no source")
	}
	for _, category := range slices.Sorted(maps.Values(bankTypes)) {
		if len(c.Categories[category]) == 0 {
			return fmt.Errorf("bank_codes has no tiers for %s", category)
		}
	}
	for _, category := range slices.Sorted(maps.Keys(c.Categories)) {
		if err := checkTiers(category, c.Categories[category]); err != nil {
			return err
		}
	}
	return nil
}

func checkTiers(category string, tiers []CodeTier) error {
	prev := 0
	for i, t := range tiers {
		name := fmt.Sprintf("bank_codes.%s[%d]", category, i)
		switch {
		case t.First < 1 || t.Last < t.First:
			return fmt.Errorf("%s must have 1 <= first <= last, not %d to %d", name, t.First, t.Last)
		case t.First <= prev:
			return fmt.Errorf("%s starts at %d, but the tier before it ends at %d", name, t.First, prev)
		case len(t.NIPPrefix)+t.NIPDigits != nipCodeLength:
			return fmt.Errorf("%s must make NIP codes of %d digits", name, nipCodeLength)
		case strings.Trim(t.NIPPrefix+t.NUBANPrefix, "0123456789") != "":
			return fmt.Errorf("%s prefixes must be digits", name)
		case t.Last >= pow10(t.NIPDigits) || t.Last >= pow10(t.NUBANDigits):
			return fmt.Errorf("%s ends at %d, which does not fit its digits", name, t.Last)
		}
		if _, err := world.NormaliseBankCode(t.NUBAN(t.First)); err != nil {
			return fmt.Errorf("%s must make NUBAN codes of 3, 5 or 6 digits", name)
		}
		prev = t.Last
	}
	return nil
}

func pow10(n int) int {
	out := 1
	for range n {
		out *= 10
	}
	return out
}

func (p *Pack) CodeTiers(bankType string) (string, []CodeTier) {
	category := p.DepositInsurance.BankTypes[bankType]
	return category, p.BankCodes.Categories[category]
}
