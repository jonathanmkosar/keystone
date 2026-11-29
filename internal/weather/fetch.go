package weather

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jonathanmkosar/keystone/internal/sharedservice"
)

// get asks a source for one address and returns its body, or a *Failed
// that says how the call went. Its words never name the address, which
// holds the coordinates.
func get(ctx context.Context, hc *http.Client, address string, header http.Header, maxBytes int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, &Failed{Outcome: sharedservice.Outcome{Why: sharedservice.Unavailable}, Reason: "its address could not be written"}
	}
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := hc.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &Failed{Outcome: sharedservice.Outcome{Why: sharedservice.Unavailable}, Reason: "it could not be reached"}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	switch {
	case err != nil:
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &Failed{Outcome: sharedservice.Outcome{Why: sharedservice.Unavailable}, Status: resp.StatusCode, Reason: "its answer could not be read"}
	case int64(len(body)) > maxBytes:
		return nil, &Failed{Outcome: sharedservice.Outcome{Why: sharedservice.Unavailable}, Status: resp.StatusCode, Reason: fmt.Sprintf("its answer was longer than %d bytes", maxBytes)}
	}
	switch code := resp.StatusCode; {
	case code == http.StatusOK:
		return body, nil
	case code == http.StatusTooManyRequests:
		return nil, &Failed{Outcome: sharedservice.Outcome{Why: sharedservice.RateLimited, Wait: retryAfter(resp.Header.Get("Retry-After"), time.Now())},
			Status: code, Reason: "it is limiting calls"}
	case code >= 400 && code < 500:
		return nil, &Failed{Outcome: sharedservice.Outcome{Why: sharedservice.Answered}, Answered: true, Status: code, Reason: reasonOf(body, code)}
	default:
		return nil, &Failed{Outcome: sharedservice.Outcome{Why: sharedservice.Unavailable}, Status: code, Reason: fmt.Sprintf("it answered with status %d", code)}
	}
}

// retryAfter reads a Retry-After header: seconds, or a date. Zero when
// there is none.
func retryAfter(v string, now time.Time) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil && t.After(now) {
		return t.Sub(now)
	}
	return 0
}

// reasonOf is a refusal's reason in a source's own words, cut short: an
// Open-Meteo error's reason, or a problem's detail or title.
func reasonOf(body []byte, code int) string {
	var e struct {
		Reason string `json:"reason"`
		Detail string `json:"detail"`
		Title  string `json:"title"`
	}
	_ = json.Unmarshal(body, &e)
	for _, s := range []string{e.Reason, e.Detail, e.Title} {
		if s = clip(oneLine(s), 200); s != "" {
			return s
		}
	}
	return fmt.Sprintf("it refused the request (status %d)", code)
}

// oneLine is text with its control characters made spaces and its spaces
// folded.
func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

func clip(s string, most int) string {
	r := []rune(s)
	if len(r) <= most {
		return s
	}
	return strings.TrimSpace(string(r[:most-1])) + "…"
}
