package webhook

import (
	"crypto/ed25519"
	"encoding/base64"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"
)

const (
	IDHeader        = "webhook-id"
	TimestampHeader = "webhook-timestamp"
	SignatureHeader = "webhook-signature"
)

func schedule() []time.Duration {
	return []time.Duration{0, 5 * time.Second, 30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute, 2 * time.Hour, 5 * time.Hour, 10 * time.Hour, 14 * time.Hour, 20 * time.Hour, 20 * time.Hour}
}

func Retry(attempts int) (time.Duration, bool) {
	s := schedule()
	if attempts >= len(s) {
		return 0, false
	}
	d := s[attempts]
	if d <= 0 {
		return d, true
	}
	return d + time.Duration(rand.Int64N(int64(d)/5+1)) - d/10, true
}

func Sign(key ed25519.PrivateKey, id string, ts int64, body []byte) string {
	msg := []byte(id + "." + strconv.FormatInt(ts, 10) + ".")
	msg = append(msg, body...)
	return "v1a," + base64.StdEncoding.EncodeToString(ed25519.Sign(key, msg))
}

func SetHeaders(h http.Header, key ed25519.PrivateKey, id string, ts int64, body []byte) {
	h.Set(IDHeader, id)
	h.Set(TimestampHeader, strconv.FormatInt(ts, 10))
	h.Set(SignatureHeader, Sign(key, id, ts, body))
}
