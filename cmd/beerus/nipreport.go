package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/evolutionlabs-core/beerus/internal/control"
	"github.com/evolutionlabs-core/beerus/internal/money"
)

type nipParticipant struct {
	Bank   string `json:"bank_id"`
	Code   string `json:"nip_code"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type nipPosition struct {
	Bank     string    `json:"bank_id"`
	Code     string    `json:"nip_code"`
	Position int64     `json:"position_minor"`
	OpenIn   int64     `json:"open_inward_minor"`
	OpenOut  int64     `json:"open_outward_minor"`
	Headroom int64     `json:"headroom_minor"`
	Next     time.Time `json:"next_session"`
}

type nipSettlement struct {
	Sessions int        `json:"sessions"`
	Problems []string   `json:"problems"`
	Delayed  []nipDelay `json:"delayed"`
}

type nipDelay struct {
	Bank      string    `json:"bank_id"`
	Until     time.Time `json:"until_at"`
	Transfers int       `json:"transfers"`
}

func printParticipants(out map[string]any) error {
	rows, err := decodeList[nipParticipant](out)
	if err != nil {
		return err
	}
	slices.SortFunc(rows, func(a, b nipParticipant) int { return strings.Compare(a.Code, b.Code) })
	w := newTable()
	fmt.Fprintln(w, "BANK\tCODE\tNAME\tSTATUS")
	for _, r := range rows {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", r.Bank, r.Code, r.Name, r.Status)
	}
	if err := w.Flush(); err != nil {
		return fmt.Errorf("print participants: %w", err)
	}
	return nil
}

func printPositions(out map[string]any, faults []control.Fault) error {
	rows, err := decodeList[nipPosition](out)
	if err != nil {
		return err
	}
	held := map[string]time.Time{}
	for _, f := range faults {
		if f.Kind == control.FaultSettlementDelay && f.Until != nil {
			held[f.Bank] = *f.Until
		}
	}
	slices.SortFunc(rows, func(a, b nipPosition) int { return strings.Compare(a.Code, b.Code) })
	w := newTable()
	fmt.Fprintln(w, "BANK\tCODE\tPOSITION\tOPEN IN\tOPEN OUT\tHEADROOM\tSETTLES")
	for _, r := range rows {
		settles := stamp(r.Next)
		if until, ok := held[r.Bank]; ok {
			settles = "held until " + stamp(until)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r.Bank, r.Code, money.FormatNaira(r.Position), money.FormatNaira(r.OpenIn), money.FormatNaira(r.OpenOut), money.FormatNaira(r.Headroom), settles)
	}
	if err := w.Flush(); err != nil {
		return fmt.Errorf("print positions: %w", err)
	}
	return nil
}

func printSettlement(out map[string]any) error {
	s, err := decodeMap[nipSettlement](out)
	if err != nil {
		return err
	}
	if len(s.Problems) == 0 {
		fmt.Printf("Balanced: %s posted.\n", plural(s.Sessions, "session", "sessions"))
	} else {
		fmt.Printf("Not balanced: %s.\n", plural(len(s.Problems), "problem", "problems"))
		for _, p := range s.Problems {
			fmt.Println("  " + p)
		}
	}
	if len(s.Delayed) == 0 {
		return nil
	}
	slices.SortFunc(s.Delayed, func(a, b nipDelay) int { return strings.Compare(a.Bank, b.Bank) })
	fmt.Println()
	w := newTable()
	fmt.Fprintln(w, "BANK\tTRANSFERS\tSTATE")
	for _, d := range s.Delayed {
		fmt.Fprintf(w, "%s\t%d\theld until %s\n", d.Bank, d.Transfers, stamp(d.Until))
	}
	if err := w.Flush(); err != nil {
		return fmt.Errorf("print settlement: %w", err)
	}
	return nil
}
