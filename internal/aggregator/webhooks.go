package aggregator

import (
	"bytes"
	"fmt"
	"io"
	"net/http"

	"github.com/evolutionlabs-core/beerus/internal/webhook"
)

func (a *App) dueDeliveries() []Delivery {
	real := a.clock.Real()
	out := []Delivery{}
	for _, d := range a.st.Deliveries {
		if d.Status == "pending" && !real.Before(d.NextReal) {
			d.Status = "sending"
			out = append(out, *d)
		}
	}
	return out
}

func (a *App) deliver(d Delivery) {
	p := a.partnerOf(d.PartnerID)
	status, errText := 0, ""
	if p == nil || p.WebhookURL == "" {
		errText = "no webhook endpoint"
	} else {
		ts := a.clock.Real().Unix()
		req, err := http.NewRequest(http.MethodPost, p.WebhookURL, bytes.NewReader(d.Body))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("User-Agent", "Beerus-Connect-Webhooks/1")
			webhook.SetHeaders(req.Header, a.key.Private, d.ID, ts, d.Body)
			resp, err := a.client.Do(req)
			if err == nil {
				status = resp.StatusCode
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
				resp.Body.Close()
			} else {
				errText = err.Error()
			}
		} else {
			errText = err.Error()
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, x := range a.st.Deliveries {
		if x.ID != d.ID {
			continue
		}
		x.Attempts++
		x.LastStatus = status
		x.LastError = errText
		switch {
		case status >= 200 && status < 300:
			x.Status = "delivered"
			x.LastError = ""
		case p == nil || p.WebhookURL == "":
			x.Status = "no_endpoint"
		default:
			wait, retry := webhook.Retry(x.Attempts)
			if !retry {
				x.Status = "failed"
				break
			}
			x.Status = "pending"
			x.NextReal = a.clock.Real().Add(wait)
			if errText == "" {
				x.LastError = fmt.Sprintf("HTTP %d", status)
			}
		}
		a.dirty()
	}
}

func (a *App) Replay(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, d := range a.st.Deliveries {
		if d.ID == id {
			d.Status = "pending"
			d.Attempts = 0
			d.NextReal = a.clock.Real()
			a.dirty()
			a.poke()
			return nil
		}
	}
	return errNotFound
}
