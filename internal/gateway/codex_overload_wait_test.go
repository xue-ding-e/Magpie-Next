package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

const codexOverloadWithDelay = `{"message":"Our servers are currently overloaded. Please try again later.","type":"service_unavailable_error","param":null,"code":"server_is_overloaded","headers":{"retry-after":"332","retry-after-ms":"332000"}}`

// ChatGPT can put Retry-After in response.error.headers on a successful
// HTTP stream. Neither the same turn nor a later chat should send it the
// same model again while that wait stands. Another account may still serve it.
func TestCodexOverloadWait(t *testing.T) {
	for _, tc := range []struct {
		name   string
		spare  bool
		stream bool
		routed bool
		chat   string
	}{
		{name: "one account HTTP"},
		{name: "one account stream", stream: true},
		{name: "routed account stream", stream: true, routed: true},
		{name: "pool HTTP", spare: true},
		{name: "pool stream", spare: true, stream: true},
		{name: "translated stream", stream: true, chat: "true"},
		{name: "translated whole reply", stream: true, chat: "false"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.spare {
				codexSignedIn(t, "spare@example.com")
			} else {
				codexSignedIn(t)
			}
			pause := retryPause
			retryPause = time.Millisecond
			t.Cleanup(func() { retryPause = pause })

			var refused, answered atomic.Int32
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.Copy(io.Discard, r.Body)
				if r.Header.Get("chatgpt-account-id") == "acct-2" {
					answered.Add(1)
					w.Header()["Content-Type"] = nil
					io.WriteString(w, codexAnswer)
					return
				}
				refused.Add(1)
				if tc.stream {
					w.Header()["Content-Type"] = nil
					io.WriteString(w, sse(
						`data: {"type":"response.created","response":{"id":"rejected"}}`,
						`data: {"type":"response.failed","response":{"id":"rejected","status":"failed","error":`+codexOverloadWithDelay+`}}`,
					))
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(529)
				io.WriteString(w, `{"error":`+codexOverloadWithDelay+`}`)
			}))
			t.Cleanup(up.Close)
			base := provider.CodexBase
			provider.CodexBase = up.URL + CodexPath
			t.Cleanup(func() { provider.CodexBase = base })

			s := New()
			ask := func(session, pin string) *httptest.ResponseRecorder {
				body := oneAccountTurn
				if tc.routed {
					body = string(withModel([]byte(body), "codex/gpt-5.5"))
				}
				path, token := CodexPath+"/responses", "chatgpt-token"
				if tc.chat != "" {
					path, token = "/v1/chat/completions", TokenFor("opencode")
					body = `{"model":"codex/gpt-5.5","messages":[{"role":"user","content":"ping"}],"stream":` + tc.chat + `}`
				}
				req := httptest.NewRequest("POST", path, strings.NewReader(body))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Chatgpt-Account-Id", "acct-1")
				req.Header.Set("Session_Id", session)
				if pin != "" {
					req.Header.Set(AccountHeader, pin)
				}
				rec := httptest.NewRecorder()
				s.Handler().ServeHTTP(rec, req)
				return rec
			}
			first := ask("first", "")
			if n := refused.Load(); n != 1 {
				t.Errorf("overloaded account was asked %d times on the first request, want once", n)
			}
			if tc.spare && (answered.Load() != 1 || !strings.Contains(first.Body.String(), "hello") || strings.Contains(first.Body.String(), "server_is_overloaded")) {
				t.Fatalf("did not fall back to the spare account: %d %s", first.Code, first.Body)
			}
			pin := ""
			if tc.spare {
				pin = "me@example.com"
			}
			again := ask("another-chat", pin)
			if n := refused.Load(); n != 1 {
				t.Errorf("overloaded account was asked %d times after another chat, want once", n)
			}
			delay, err := strconv.Atoi(again.Header().Get("Retry-After"))
			if again.Code != 529 || err != nil || delay < 300 || delay > 332 || !strings.Contains(again.Body.String(), "server_is_overloaded") {
				t.Errorf("cooling account returned %d with Retry-After %q, body %s", again.Code, again.Header().Get("Retry-After"), again.Body)
			}
		})
	}
}

func TestCodexOverloadSharesWaitBeforeRetrying(t *testing.T) {
	for _, model := range []string{"gpt-5.5", "codex/gpt-5.5"} {
		t.Run(model, func(t *testing.T) {
			failure := strings.NewReplacer(`"332"`, `"8"`, `"332000"`, `"8000"`).Replace(codexOverloadWithDelay)
			o := &overloadedBackend{replies: []reply{{529, "application/json", `{"error":` + failure + `}`}}}
			oneCodexAccount(t, o)
			body := string(withModel([]byte(oneAccountTurn), model))
			ctx, cancel := context.WithCancel(t.Context())
			first := httptest.NewRequest("POST", CodexPath+"/responses", strings.NewReader(body)).WithContext(ctx)
			first.Header.Set("Authorization", "Bearer chatgpt-token")
			first.Header.Set("Chatgpt-Account-Id", "acct-1")
			s := New()
			done := make(chan struct{})
			go func() {
				defer close(done)
				s.Handler().ServeHTTP(httptest.NewRecorder(), first)
			}()
			defer func() { cancel(); <-done }()
			deadline := time.Now().Add(4 * time.Second)
			for {
				if _, ok := RestOf("codex@me@example.com/gpt-5.5"); ok {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("the retry deadline was not shared while the first request was waiting")
				}
				time.Sleep(10 * time.Millisecond)
			}
			secondCtx, endSecond := context.WithTimeout(t.Context(), 4*time.Second)
			defer endSecond()
			second := httptest.NewRequest("POST", CodexPath+"/responses", strings.NewReader(body)).WithContext(secondCtx)
			second.Header = first.Header.Clone()
			second.Header.Set("Session_Id", "another-chat")
			rec := httptest.NewRecorder()
			s.Handler().ServeHTTP(rec, second)
			if n := o.asked(); rec.Code != 529 || rec.Header().Get("Retry-After") == "" || n != 1 {
				t.Fatalf("second request returned %d with Retry-After %q, upstream asked %d times", rec.Code, rec.Header().Get("Retry-After"), n)
			}
		})
	}
}
