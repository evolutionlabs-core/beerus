package server

import (
	"context"
	"errors"
	"fmt"
	"github.com/evolutionlabs-core/beerus/internal/control"
	"net/http"

	"github.com/evolutionlabs-core/beerus/internal/nip"
)

func (s *Sender) Quote(ctx context.Context, req control.TransferRequest) (control.TransferResult, error) {
	if err := CheckRequest(req); err != nil {
		return control.TransferResult{}, err
	}
	if req.ToBank == "" {
		req.ToBank = req.FromBank
	}
	rt, err := s.route(ctx, req)
	if err != nil {
		return control.TransferResult{}, err
	}
	return Quoter{Fees: s.Fees, Clock: s.Clock, Enquirer: quoteEnquirer{s}}.Quote(ctx, s.Books(), rt, req)
}

type quoteEnquirer struct {
	s *Sender
}

func (q quoteEnquirer) Enquire(ctx context.Context, rt Route, nuban string) (string, error) {
	return q.s.enquire(ctx, rt, nuban, "")
}

func (s *Sender) enquire(ctx context.Context, rt Route, nuban, tail string) (string, error) {
	c, err := s.NIBSS()
	if err != nil {
		return "", err
	}
	out, err := c.Enquire(ctx, rt.ToCode, nuban)
	var away *control.UnavailableError
	if errors.As(err, &away) {
		return "", control.Refused(http.StatusServiceUnavailable, nip.Unavailable, "nibss_unavailable", errors.New("NIBSS is not available right now"+tail))
	}
	var refused *control.PeerError
	if errors.As(err, &refused) {
		return "", control.Refused(http.StatusBadGateway, nip.SystemError, "bad_gateway", errors.New("NIBSS refused the name enquiry"))
	}
	if err != nil {
		return "", err
	}
	return enquiryResult(rt.ToName, out, tail)
}

func enquiryResult(name string, out nip.NameEnquiry, tail string) (string, error) {
	switch out.Code {
	case nip.OK:
		return out.AccountName, nil
	case nip.Unavailable:
		return "", control.Refused(http.StatusServiceUnavailable, nip.Unavailable, "bank_unavailable", fmt.Errorf("%s is not available right now%s", name, tail))
	case nip.InvalidAccount:
		return "", control.Refused(http.StatusUnprocessableEntity, nip.InvalidAccount, "invalid_account", fmt.Errorf("that is not a valid account at %s%s", name, tail))
	case nip.NoRecord:
		return "", control.Refused(http.StatusUnprocessableEntity, nip.NoRecord, "no_record", fmt.Errorf("%s has no such account%s", name, tail))
	}
	return "", control.Refused(http.StatusUnprocessableEntity, nip.SystemError, "unknown_bank", errors.New(out.Message))
}

func (s *Sender) NameEnquiry(ctx context.Context, toBank, nuban string) (string, error) {
	rt, err := s.route(ctx, control.TransferRequest{FromBank: s.Own().ID, ToBank: toBank, To: nuban})
	if err != nil {
		return "", err
	}
	if rt.FromBank != rt.ToBank {
		return s.enquire(ctx, rt, nuban, "")
	}
	name, err := s.Books().NameEnquiry(ctx, nuban)
	switch {
	case errors.Is(err, nip.ErrNoRecord):
		return enquiryResult(rt.ToName, nip.NameEnquiry{Code: nip.NoRecord}, "")
	case errors.Is(err, nip.ErrInvalidAccount):
		return enquiryResult(rt.ToName, nip.NameEnquiry{Code: nip.InvalidAccount}, "")
	}
	return name, err
}
