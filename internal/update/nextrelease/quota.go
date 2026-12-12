package nextrelease

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"
)

var errAPIQuota = errors.New("GitHub REST API rate limit")

// Checks and release history share the app's anonymous API quota. The
// public release downloads use the same proxy and have their own HTTP status.
var apiResume atomic.Int64

type quotaTransport struct{ http.RoundTripper }

func (t quotaTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Host != "api.github.com" {
		return t.RoundTripper.RoundTrip(req)
	}
	if time.Now().Unix() < apiResume.Load() {
		return nil, errAPIQuota
	}
	resp, err := t.RoundTripper.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusTooManyRequests && !(resp.StatusCode == http.StatusForbidden &&
		(resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != "")) {
		return resp, nil
	}
	resp.Body.Close()
	now := time.Now()
	reset, _ := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64)
	retry := resp.Header.Get("Retry-After")
	if seconds, err := strconv.ParseUint(retry, 10, 32); err == nil {
		reset = max(reset, now.Unix()+int64(seconds))
	} else if date, err := http.ParseTime(retry); err == nil {
		reset = max(reset, date.Unix())
	}
	if reset <= now.Unix() {
		reset = now.Add(time.Minute).Unix()
	}
	for old := apiResume.Load(); old < reset && !apiResume.CompareAndSwap(old, reset); old = apiResume.Load() {
	}
	return nil, fmt.Errorf("%w (HTTP %d)", errAPIQuota, resp.StatusCode)
}
