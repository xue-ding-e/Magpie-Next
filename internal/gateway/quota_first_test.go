package gateway

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// The three weekly resets straddle a clock hour. The first account is
// overloaded, and the third has ten points more left than the second.
func TestQuotaFirstCodexFailover(t *testing.T) {
	codexSignedIn(t, "second@example.com", "third@example.com")
	reset := time.Now().Truncate(time.Hour).Add(160 * time.Hour)
	limits := map[string]provider.Allowance{
		"me@example.com":     week(4, reset.Add(22*time.Minute)),
		"second@example.com": week(31, reset.Add(32*time.Minute)),
		"third@example.com":  {{Used: 21, Resets: reset.Add(90 * time.Minute), Span: 7 * 24 * time.Hour, Credits: true}},
	}
	// A separate credit balance is visible, but spending it is disabled.
	if err := provider.SetCodexCredits("third@example.com", false); err != nil {
		t.Fatal(err)
	}
	old := allowances
	t.Cleanup(func() { allowances = old })
	allowances = func(string) map[string]provider.Allowance { return limits }
	p, err := provider.Find("codex")
	if err != nil {
		t.Fatal(err)
	}
	p.ResetPriority = &provider.ResetPriority{Hours: 48, Window: "any"}
	if err := provider.Save(*p); err != nil {
		t.Fatal(err)
	}
	var tried []string
	chatgptRefusing(t, &tried, func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "332")
		w.WriteHeader(529)
		io.WriteString(w, chatgptOverloaded)
	})
	s := New()
	for range 2 {
		code, body := resetPost(t, s)
		if code != 200 || !strings.Contains(body, "pong") {
			t.Fatalf("Codex turn returned %d %s", code, body)
		}
	}
	if !slices.Equal(tried, []string{"acct-1", "acct-3", "acct-3"}) {
		t.Fatalf("96%%, 69%%, 79%% left, first overloaded: tried %v, want 1 → 3 then 3 during cooldown", tried)
	}
	found := false
	for _, r := range s.Trace(t.Context(), 0, 0).Routes {
		if len(r.Tries) != 2 {
			continue
		}
		found = true
		if len(r.Order) != 3 || r.Order[1].Used != 21 || r.Order[1].Credits || r.Order[2].Used != 31 || !sameQuotaBand(r.Order[1], r.Order[2]) {
			t.Fatalf("trace lost the comparison of the two remaining accounts: %+v", r.Order)
		}
	}
	if !found {
		t.Fatal("missing two-attempt route")
	}
}

func quotaAccounts(t *testing.T, limits map[string]provider.Allowance) (provider.Provider, []candidate) {
	t.Helper()
	fresh(t)
	old := allowances
	t.Cleanup(func() { allowances = old })
	allowances = func(string) map[string]provider.Allowance { return limits }
	var cs []candidate
	for _, user := range []string{"a", "b", "c"} {
		p := provider.Provider{ID: "codex", Account: &provider.Account{Agent: "codex", User: user}}
		cs = append(cs, candidate{p: p, model: "gpt-5.5", rest: "codex@" + user})
	}
	return cs[0].p, cs
}

func TestQuotaFirstAccountOrder(t *testing.T) {
	reset := time.Now().Truncate(time.Hour).Add(96 * time.Hour)
	limits := map[string]provider.Allowance{
		"a": week(31, reset),
		"b": week(21, reset.Add(58*time.Minute)),
		"c": week(4, reset.Add(2*time.Hour)),
	}
	p, cs := quotaAccounts(t, limits)
	check := func(label, want string) {
		t.Helper()
		var got string
		for _, c := range route(p, cs, "gpt-5.5", provider.Responses) {
			got += c.p.Account.User
		}
		if got != want {
			t.Errorf("%s: got %s, want %s", label, got, want)
		}
	}
	check("same hour and across hours", "cba")
	limits["c"] = append(limits["c"], provider.Limit{Model: "gpt-5.5", Span: 5 * time.Hour, Resets: reset.Add(-94 * time.Hour), Used: 75})
	check("tightest applicable window", "bac")
	limits["c"][1].Model = "other"
	check("another model's limit", "cba")
	p.Routing = provider.Ordered
	check("manual order", "abc")
	p.Routing = ""
	p.ResetPriority = &provider.ResetPriority{Hours: 130, Window: "week", Order: "soonest"}
	check("explicit earliest reset", "abc")
	p.ResetPriority.Order = ""
	check("current strategy within priority", "cba")
	limits["a"] = week(97, time.Now().Add(2*time.Hour))
	p.ResetPriority.Hours = 48
	check("selected reset then ordinary failover", "acb")
	p.ResetPriority = nil
	limits["a"] = week(31, reset)
	limits["b"] = week(21, reset.Add(24*time.Hour))
	limits["c"] = week(4, reset.Add(24*time.Hour+time.Minute))
	check("one day from the earliest, no chaining", "bac")
	cs[1], cs[2] = cs[2], cs[1]
	check("list order cannot bridge the 24-hour boundary", "bac")
}

func TestQuotaFirstGroupSlots(t *testing.T) {
	reset := time.Now().Truncate(time.Hour).Add(100 * time.Hour)
	limits := map[string]provider.Allowance{
		"a": week(31, reset), "b": week(50, reset.Add(time.Hour)), "c": week(21, reset.Add(2*time.Hour)),
	}
	_, cs := quotaAccounts(t, limits)
	group := provider.Provider{ID: provider.GroupPrefix + "same"}
	cs[1].p.ID = "another"
	check := func(want string) {
		t.Helper()
		var users string
		for _, c := range route(group, cs, "", provider.Responses) {
			users += c.p.Account.User
		}
		if users != want {
			t.Fatalf("group slots %s, want %s", users, want)
		}
	}
	check("cba") // another provider keeps its middle slot
	cs[2].model = "other-model"
	check("abc")
	cs[2].model = cs[0].model
	limits["c"][0].Span = 30 * 24 * time.Hour
	check("abc") // a monthly percentage cannot displace a weekly one
	limits["c"] = week(31, reset.Add(2*time.Hour))
	check("abc") // equal shares and no usage yet
	served(cs[0].restKey(), cs[0].restKey(), 3000)
	t.Cleanup(forgetRouting)
	check("cba") // recent tokens break the tie
}

func quotaPlan(p provider.Provider, cs []candidate) ([]candidate, planned) {
	ranked, wg := weigh(p, cs, "gpt-5.5", provider.Responses)
	var pl planned
	for _, c := range ranked {
		pl.order = append(pl.order, weighed(c, p, wg, false, provider.Responses))
	}
	return ranked, pl
}

func TestQuotaFirstAutoAffinity(t *testing.T) {
	const scope = "codex/gpt-5.5"
	for _, tc := range []struct {
		name, mode string
		within     bool
		gap        float64
		want       string
	}{
		{"new turn with warm cache", "", false, 10, "a"},
		{"warm cache at five points", "", false, 5, "a"},
		{"small change", "", false, 4.99, "a"},
		{"tool loop", "", true, 10, "a"},
		{"session", provider.AffinitySession, false, 10, "a"},
		{"strict", provider.AffinityStrict, false, 10, "a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reset := time.Now().Add(100 * time.Hour)
			p, cs := quotaAccounts(t, map[string]provider.Allowance{
				"a": week(21+tc.gap, reset),
				"b": week(21, reset.Add(time.Hour)),
			})
			h := http.Header{}
			h.Set(SessionHeader, "quota-first")
			body := []byte(`{"model":"gpt-5.5","input":[{"role":"user","content":"go on"}]}`)
			if tc.within {
				body = []byte(`{"model":"gpt-5.5","input":[{"role":"user","content":"read"},{"type":"function_call_output","call_id":"a","output":"ok"}]}`)
			}
			answered(stickKey(scope, h, body), cs[0], 1, Usage{CacheRead: 14000})
			ranked, pl := quotaPlan(p, cs[:2])
			got, _, aff, _ := affine(scope, tc.mode, false, false, false, false, h, provider.Responses, body, body, ranked, pl)
			if got[0].p.Account.User != tc.want || aff.Within != tc.within || (tc.want == "a" && !aff.Kept) {
				t.Fatalf("got %s, affinity %+v, want %s", got[0].p.Account.User, aff, tc.want)
			}
		})
	}
}

func TestQuotaFirstSessionLead(t *testing.T) {
	reset := time.Now().Add(120 * time.Hour)
	p, cs := quotaAccounts(t, map[string]provider.Allowance{
		"a": week(31, reset), "b": week(21, reset.Add(time.Hour)),
	})
	h := http.Header{}
	h.Set(SessionHeader, "quota-lead")
	body := []byte(`{"model":"gpt-5.5","input":"hi"}`)
	main := cs[0]
	main.model = "other"
	answered(stickKey("codex/other", h, body), main, 1, Usage{CacheRead: 18000})
	for _, mode := range []string{"", provider.AffinitySession} {
		ranked, pl := quotaPlan(p, cs[:2])
		got, _, aff, _ := affine("codex/gpt-5.5", mode, false, false, false, false, h, provider.Responses, body, body, ranked, pl)
		want := "a"
		if got[0].p.Account.User != want {
			t.Errorf("mode %q chose %s, want %s (%+v)", mode, got[0].p.Account.User, want, aff)
		}
	}
}

func TestQuotaFirstNewConversationUsesQuotaOrder(t *testing.T) {
	reset := time.Now().Add(120 * time.Hour)
	p, cs := quotaAccounts(t, map[string]provider.Allowance{
		"a": week(31, reset), "b": week(21, reset.Add(time.Hour)),
	})
	h := http.Header{}
	h.Set(SessionHeader, "quota-first-new")
	body := []byte(`{"model":"gpt-5.5","input":"new conversation"}`)
	ranked, pl := quotaPlan(p, cs[:2])
	got, _, aff, _ := affine("codex/gpt-5.5", "", false, false, false, false, h, provider.Responses, body, body, ranked, pl)
	if got[0].p.Account.User != "b" || aff.Why != "first" || aff.Kept {
		t.Fatalf("new conversation chose %s, affinity %+v, want quota leader b without cache", got[0].p.Account.User, aff)
	}
}

func TestQuotaFirstBurst(t *testing.T) {
	reset := time.Now().Add(120 * time.Hour)
	p, cs := quotaAccounts(t, map[string]provider.Allowance{
		"a": week(21, reset), "b": week(22, reset.Add(time.Hour)), "c": week(31, reset.Add(2*time.Hour)),
	})
	var got string
	for range 3 {
		ranked, pl := quotaPlan(p, cs)
		sent, trace, release := burstSpread("", nil, false, true, ranked, pl)
		defer release()
		got += sent[0].p.Account.User
		if trace.order[0].QuotaSpread != (sent[0].p.Account.User == "b") {
			t.Fatalf("trace does not explain the concurrent pick: %+v", trace.order[0])
		}
	}
	if got != "aba" {
		t.Fatalf("concurrent requests with 79%%, 78%%, 69%% left went to %s, want aba", got)
	}
}
