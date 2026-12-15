package mcp

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// RateLimited is a remote server that answered 429 (P7-10): it takes no
// more calls for a while. Wait is the wait its Retry-After gave, in
// seconds or as a date; zero when it gave none. A shared connector's
// state reads it (internal/sharedservice): a short wait cools it, a long
// one is a spent limit.
type RateLimited struct {
	Wait time.Duration
}

func (e *RateLimited) Error() string {
	if e.Wait > 0 {
		return fmt.Sprintf("the server is rate limiting calls (HTTP status 429) and asks for a wait of %s", e.Wait.Round(time.Second))
	}
	return "the server is rate limiting calls (HTTP status 429)"
}

// rateLimited reads a Retry-After header.
func rateLimited(retryAfter string) error {
	retryAfter = strings.TrimSpace(retryAfter)
	if n, err := strconv.Atoi(retryAfter); err == nil && n > 0 {
		return &RateLimited{Wait: time.Duration(n) * time.Second}
	}
	if at, err := time.Parse(time.RFC1123, retryAfter); err == nil {
		if d := time.Until(at); d > 0 {
			return &RateLimited{Wait: d}
		}
	}
	return &RateLimited{}
}
