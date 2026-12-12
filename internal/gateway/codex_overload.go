package gateway

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tidwall/gjson"
	"github.com/yetone/magpie/internal/provider"
)

// ChatGPT puts the wait in response.error.headers on response.failed.
// The held stream keeps that error object, and a whole failure wraps it
// in error. Copy just the retry hint into the headers routing reads.
func keepCodexOverloadRetry(h http.Header, status int, body []byte) {
	if !vendorOverloaded(status, body) {
		return
	}
	now := time.Now()
	delay := max(retryAfterMillis(h.Get("Retry-After-Ms")), codexOverloadHint(gjson.ParseBytes(body), now))
	keepLaterRetry(h, delay, now)
}

func keepLaterRetry(h http.Header, delay time.Duration, now time.Time) {
	if delay > retryAfterValue(h.Get("Retry-After"), now) {
		delay = min(delay, longestWait)
		h.Set("Retry-After", strconv.FormatInt(int64((delay+time.Second-1)/time.Second), 10))
	}
}

func codexOverloadHint(errorObject gjson.Result, now time.Time) time.Duration {
	if wrapped := errorObject.Get("response.error"); wrapped.IsObject() {
		errorObject = wrapped
	} else if wrapped := errorObject.Get("error"); wrapped.IsObject() {
		errorObject = wrapped
	}
	if errorObject.Get("code").String() != "server_is_overloaded" {
		return 0
	}
	headers := errorObject.Get("headers")
	return max(retryAfterValue(headers.Get("retry-after").String(), now), retryAfterMillis(headers.Get("retry-after-ms").String()))
}

func codexOverloadEventWait(data string) time.Duration {
	if !strings.Contains(data, "server_is_overloaded") {
		return 0
	}
	return codexOverloadHint(gjson.Parse(data), time.Now())
}

func retryAfterMillis(value string) time.Duration {
	ms, err := strconv.ParseInt(value, 10, 64)
	if err != nil || ms <= 0 {
		return 0
	}
	return time.Duration(min(ms, longestWait.Milliseconds())) * time.Millisecond
}

// A ChatGPT overload with an explicit wait holds only this account's model.
// An overload that names no time keeps routing's short rest.
func codexOverloadWait(c candidate, status int, h http.Header, body []byte, now time.Time) time.Duration {
	if c.p.Account == nil || c.p.Account.Agent != "codex" || c.model == "" || !vendorOverloaded(status, body) || failure(status, body) != failOther {
		return 0
	}
	return min(retryAfterValue(h.Get("Retry-After"), now), longestWait)
}

func timedCodexOverload(c candidate, r Rest) bool {
	return c.p.Account != nil && c.p.Account.Agent == "codex" && r.Model != "" && r.Why == failOther && r.By == "retry-after" && vendorOverloaded(r.Status, []byte(r.Error))
}

func codexOverloadRest(c candidate) (Rest, bool) {
	if c.p.Account == nil || c.p.Account.Agent != "codex" || c.model == "" {
		return Rest{}, false
	}
	r, ok := restOf(c.restID())
	return r, ok && timedCodexOverload(c, r)
}

func writeCodexOverloadRest(w http.ResponseWriter, from provider.Protocol, r Rest, back time.Time) {
	retryAfterOn(w, time.Until(back))
	writeErrorAs(w, from, r.Status, "overloaded_error", r.Error, "server_is_overloaded", nil)
}
