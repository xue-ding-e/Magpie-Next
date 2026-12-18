package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/tidwall/gjson"

	"github.com/yetone/magpie/internal/provider"
)

// Codex 0.177.1 on Responses Lite sends a different effort on the wire
// from the one the user picked. The clock tool also occurs on max turns.
const persistentBody = `{"model":"gpt-6.3-astra","stream":true,"store":false,
"reasoning":{"effort":"disabled","context":"all_turns"},
"client_metadata":{"x-codex-turn-metadata":"{\"reasoning_effort\":\"persistent\",\"turn_id\":\"turn-p\"}","ws_request_header_x_openai_internal_codex_responses_lite":"true"},
"input":[{"type":"additional_tools","role":"developer","tools":[{"type":"namespace","name":"clock","tools":[]}]},
{"type":"message","role":"developer","content":[{"type":"input_text","text":"setup"},{"type":"input_text","text":"<persistent_mode>test</persistent_mode>"}],
"internal_chat_message_metadata_passthrough":{"content_item_kinds":["permissions.instructions","persistent_mode.instructions"]}},
{"type":"message","role":"user","content":[{"type":"input_text","text":"go"}]}]}`

func TestCodexPersistentSocket(t *testing.T) {
	for _, routed := range []bool{false, true} {
		name := "own sign-in"
		if routed {
			name = "routed account"
		}
		t.Run(name, func(t *testing.T) {
			fresh(t)
			f := &fakeSocketBackend{frames: func(socketTurn) []string {
				return []string{
					`{"type":"response.created","response":{"id":"resp_p","model":"gpt-6.3-astra"}}`,
					`{"type":"response.output_text.delta","delta":"pong"}`,
					`{"type":"response.completed","response":{"id":"resp_p","model":"gpt-6.3-astra","usage":{"input_tokens":12,"output_tokens":8,"output_tokens_details":{"reasoning_tokens":6}}}}`,
				}
			}}
			chatgpt(t, f.ServeHTTP)
			socketOn(t)
			frame := `{"type":"response.create",` + persistentBody[1:]
			if routed {
				codexSignedIn(t, "spare@example.com")
				frame = strings.Replace(frame, `"gpt-6.3-astra"`, `"codex/gpt-6.3-astra"`, 1)
			}
			s, ts := sockServer(t)
			h := http.Header{"Authorization": {"Bearer chatgpt-token"}, "Chatgpt-Account-Id": {"acct-1"}, "User-Agent": {"codex_cli_rs/0.177.1"}, "Openai-Beta": {"responses_websockets=2026-02-06"}}
			client, _, err := dialSock(t, ts, CodexPath+"/responses", h)
			if err != nil {
				t.Fatal(err)
			}
			if end := last(client.turn(frame)); end.Get("type").String() != "response.completed" {
				t.Fatalf("reply: %s", end.Raw)
			}
			if httpCalls, n := f.counts(); httpCalls != 0 || n != 1 {
				t.Fatalf("HTTP %d, websocket turns %d", httpCalls, n)
			}
			wire := gjson.ParseBytes(f.turn(0).msg)
			turn := gjson.Parse(wire.Get("client_metadata.x-codex-turn-metadata").String())
			if wire.Get("reasoning.effort").String() != "disabled" || wire.Get("reasoning.context").String() != "all_turns" || turn.Get("reasoning_effort").String() != "persistent" {
				t.Fatalf("lost native persistent controls on the wire: %s, %s", wire.Get("reasoning"), turn.Get("reasoning_effort"))
			}
			// The client marks the part by index. The backend must receive
			// that exact instruction text without desktop bookkeeping
			// (responsesWireBody). It can be the third of several parts.
			var instruction string
			for _, item := range gjson.Get(frame, "input").Array() {
				kinds := item.Get("internal_chat_message_metadata_passthrough.content_item_kinds").Array()
				for i, part := range item.Get("content").Array() {
					if i < len(kinds) && kinds[i].Str == "persistent_mode.instructions" {
						instruction = part.Get("text").Str
					}
				}
			}
			if !strings.Contains(instruction, "<persistent_mode>") {
				t.Fatal("fixture lacks the persistent instruction")
			}
			var clock, instructions bool
			for _, item := range wire.Get("input").Array() {
				if item.Get("internal_chat_message_metadata_passthrough").Exists() {
					t.Error("desktop-only metadata reached the vendor")
				}
				if item.Get("type").Str == "additional_tools" && item.Get(`tools.#(name=="clock").type`).Str == "namespace" {
					clock = true
				}
				for _, part := range item.Get("content").Array() {
					if item.Get("role").Str == "developer" && part.Get("text").Str == instruction {
						instructions = true
					}
				}
			}
			if !clock || !instructions {
				t.Fatalf("missing native controls: clock=%v instructions=%v", clock, instructions)
			}
			records := usageRows(t, "", 1)
			if len(records) != 1 {
				t.Fatalf("want one completed usage row, got %d", len(records))
			}
			rec := records[0]
			if rec.Effort != "persistent" || rec.Reasoning != 6 {
				t.Errorf("usage effort=%q reasoning=%d, want persistent and 6", rec.Effort, rec.Reasoning)
			}
			rows := s.Trace(t.Context(), 0, 0).Routes
			if len(rows) != 1 || len(rows[0].Tries) != 1 {
				t.Fatalf("routes: %+v", rows)
			}
			if r := rows[0]; r.Effort != "persistent" || r.Tries[0].Effort != "persistent" {
				t.Errorf("asked %q and tried %q, want persistent", r.Effort, r.Tries[0].Effort)
			}
		})
	}
}

func TestCodexPersistentWholeResponse(t *testing.T) {
	codexSignedIn(t)
	bodies := make(chan []byte, 1)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/responses") {
			http.NotFound(w, r)
			return
		}
		b, _ := io.ReadAll(r.Body)
		select {
		case bodies <- b:
		default:
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, codexAnswer)
	}))
	t.Cleanup(up.Close)
	was := provider.CodexBase
	provider.CodexBase = up.URL + CodexPath
	t.Cleanup(func() { provider.CodexBase = was })
	body := `{"model":"codex/gpt-6.3-astra","input":"go","stream":false,"reasoning":{"experimental":{"persistent":{"deadline":"24h"}}},"tools":[{"type":"clock"}]}`
	code, reply := post(t, "/v1/responses", body)
	if code != 200 || !gjson.Valid(reply) {
		t.Fatalf("whole response: %d %.200s", code, reply)
	}
	select {
	case b := <-bodies:
		m := gjson.ParseBytes(b)
		if m.Get("reasoning.experimental.persistent.deadline").String() != "24h" || m.Get("reasoning.effort").Exists() || m.Get("tools.0.type").String() != "clock" {
			t.Errorf("sent reasoning %s tools %s", m.Get("reasoning"), m.Get("tools"))
		}
	default:
		t.Fatal("no upstream body")
	}
	if effort := lastRecord(t).Effort; effort != "persistent" {
		t.Errorf("recorded %q instead of persistent", effort)
	}
}

const disabledRefusal = `{"error":{"message":"Unsupported value: 'disabled' is not supported with the 'gpt-6.3-astra' model. Supported values are: 'none', 'low', 'medium', 'high', 'xhigh', and 'max'.","type":"invalid_request_error","param":"reasoning.effort","code":"unsupported_value"}}`

func TestCodexPersistentAccounts(t *testing.T) {
	for _, tc := range []struct {
		name          string
		listed, other bool
		want          string
	}{
		{"known", false, false, "acct-2:disabled"},
		{"refused", true, false, "acct-1:disabled,acct-2:disabled"},
		{"other field", true, true, "acct-1:disabled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			codexSignedIn(t, "spare@example.com")
			forgetCodexLists(t)
			effortRefusals.Lock()
			old := effortRefusals.m
			effortRefusals.m = map[string]effortRefusal{}
			effortRefusals.Unlock()
			t.Cleanup(func() { effortRefusals.Lock(); effortRefusals.m = old; effortRefusals.Unlock() })
			var mu sync.Mutex
			var tries []string
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				account := r.Header.Get("chatgpt-account-id")
				if strings.HasSuffix(r.URL.Path, "/models") {
					levels := `{"effort":"medium"},{"effort":"max"}`
					if account == "acct-2" || tc.listed {
						levels += `,{"effort":"persistent"}`
					}
					io.WriteString(w, `{"models":[{"slug":"gpt-6.3-astra","visibility":"list","supported_reasoning_levels":[`+levels+`]}]}`)
					return
				}
				if !strings.HasSuffix(r.URL.Path, "/responses") {
					http.NotFound(w, r)
					return
				}
				b, _ := io.ReadAll(r.Body)
				effort := gjson.GetBytes(b, "reasoning.effort").String()
				mu.Lock()
				tries = append(tries, account+":"+effort)
				mu.Unlock()
				if account == "acct-1" && effort == "disabled" {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(400)
					body := disabledRefusal
					if tc.other {
						body = strings.Replace(body, "reasoning.effort", "text.verbosity", 1)
					}
					io.WriteString(w, body)
					return
				}
				io.WriteString(w, codexAnswer)
			}))
			defer up.Close()
			saved := provider.CodexBase
			provider.CodexBase = up.URL + CodexPath
			t.Cleanup(func() { provider.CodexBase = saved })
			p, err := provider.Find("codex")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := p.Fetch(context.Background()); err != nil {
				t.Fatal(err)
			}
			s := New()
			ask := func(body, want string, status int) {
				t.Helper()
				code, response := codexAskOn(s, body)
				mu.Lock()
				got := strings.Join(tries, ",")
				tries = nil
				mu.Unlock()
				if code != status || got != want {
					t.Fatalf("got %d [%s], want %d [%s]: %.240s", code, got, status, want, response)
				}
			}
			if tc.other {
				ask(persistentBody, tc.want, 400)
				return
			}
			ask(persistentBody, tc.want, 200)
			ask(persistentBody, "acct-2:disabled", 200)
			// A fixed effort wins even if a client retained old metadata.
			ask(strings.Replace(persistentBody, "disabled", "max", 1), "acct-1:max", 200)
		})
	}
}

func TestCodexPersistentMarkers(t *testing.T) {
	const hint = `{"reasoning_effort":"persistent"}`
	const disabled = `{"reasoning":{"effort":"disabled"}}`
	for _, tc := range []struct{ name, body, header, want string }{
		{"header", disabled, hint, "persistent"},
		{"no turn", disabled, "", "disabled"},
		{"malformed", disabled, `{"reasoning_effort":"persistent"`, "disabled"},
		{"message alone", `{"reasoning":{"effort":"disabled"},"input":"persistent","tools":[{"type":"clock"}]}`, "", "disabled"},
		{"turn object", `{"reasoning":{"effort":"disabled"},"client_metadata":{"x-codex-turn-metadata":{"reasoning_effort":"persistent"}}}`, "", "persistent"},
		{"body before header", `{"reasoning":{"effort":"disabled"},"client_metadata":{"x-codex-turn-metadata":{"reasoning_effort":"max"}}}`, hint, "disabled"},
		{"explicit off", `{"reasoning":{"effort":"none"}}`, hint, "none"},
		{"updated", `{"reasoning":{"effort":"disabled"},"input":[{"type":"configuration_update","reasoning":{"effort":"high"}}]}`, hint, "high"},
		{"no fixed effort", `{"reasoning":{"summary":"auto"}}`, "", ""},
		{"conflicting deadline", `{"reasoning":{"effort":"low","experimental":{"persistent":{"deadline":"24h"}}}}`, "", "low"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := http.Header{}
			h.Set(turnMetadataHeader, tc.header)
			body := []byte(tc.body)
			m := requestSessionMetadata(h, body)
			if got := m.reasoningMode(provider.Responses, body, requestEffort(provider.Responses, body)); got != tc.want {
				t.Fatalf("mode %q, want %q", got, tc.want)
			}
			if got := m.reasoningMode(provider.Chat, body, "disabled"); got != "disabled" {
				t.Fatalf("mode leaked to Chat: %q", got)
			}
		})
	}
}

func TestCodexPersistentNoEffortUpdate(t *testing.T) {
	// A fixed effort followed by a persistent turn must not become
	// a fixed-effort request plus a synthetic configuration_update.
	const who = "test-persistent-update"
	first := effortTurn(who, "high", "start")
	next := effortTurn(who, "disabled", "start", "continue")
	withEffortUpdates(who, who, "gpt-6.3-astra", "high", []byte(first))
	if b, changed := withEffortUpdates(who, who, "gpt-6.3-astra", "persistent", []byte(next)); changed {
		t.Fatalf("rewrote the native request: %s", b)
	}
}
