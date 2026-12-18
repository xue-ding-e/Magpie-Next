package gateway

import (
	"cmp"
	"slices"
	"time"

	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/routes"
)

// Keep a warm cache across small changes in the vendor's percentage.
// Within a turn the account that wrote the reasoning still owns it.
const quotaSwitchPoints = 5

// quotaFirst refines Smart's renewal order only in the slots belonging to
// comparable accounts. A group's other providers, models and keys keep
// their places. An explicit reset queue is a separate pool.
func quotaFirst(p provider.Provider, order []int, cs []candidate, seats []routes.Seat, wg weighing) []int {
	type pool struct {
		provider, member, model, effort string
		fast, ultra, preferred          bool
		span                            time.Duration
		earliest                        time.Time
	}
	type entry struct {
		pos, seat int
		reset     time.Time
	}
	pools := make(map[pool][]entry)
	for pos, i := range order {
		c, s := cs[i], seats[i]
		if !s.Account || !s.Known || s.Resting || s.First || s.LeftIn != "" ||
			s.Used >= usedShare || s.Used >= lowShare && !s.WeekLow || s.Unreached > 0 || !s.Lapse.IsZero() {
			continue
		}
		l := wg.lefts[c.allowanceKey()]
		// Only a real, active budget renewal. A projected start, expiring
		// credit pack or auto-used reset still follows its own deadline.
		if l.budget == 0 || len(l.renews) == 0 || l.renews[0].IsZero() || len(s.Soon) == 0 || !l.renews[0].Equal(s.Soon[0]) {
			continue
		}
		key := pool{provider: c.p.ID, member: c.member, model: c.model, effort: c.effort,
			fast: c.fast, ultra: c.ultra, span: l.budget, preferred: !l.reset.IsZero()}
		if key.preferred && p.ResetPriority != nil && p.ResetPriority.Order == "soonest" {
			key.earliest = l.reset.UTC()
		}
		pools[key] = append(pools[key], entry{pos, i, l.renews[0]})
	}
	var bands []int
	for _, entries := range pools {
		if len(entries) < 2 {
			continue
		}
		// Anchor each day at its first actual reset. Comparing pairs
		// within 24h in a sort comparator would be non-transitive.
		positions := make([]int, len(entries))
		for i, e := range entries {
			positions[i] = e.pos
		}
		slices.SortStableFunc(entries, func(a, b entry) int { return a.reset.Compare(b.reset) })
		for start, end := 0, 0; start < len(entries); start = end {
			end = start + 1
			for end < len(entries) && entries[end].reset.Sub(entries[start].reset) <= 24*time.Hour {
				end++
			}
			peers := entries[start:end]
			if len(peers) < 2 {
				continue
			}
			if bands == nil {
				bands = make([]int, len(cs))
			}
			id := peers[0].seat + 1
			for _, e := range peers {
				bands[e.seat] = id
			}
			slices.SortFunc(peers, func(a, b entry) int {
				x, y := seats[a.seat], seats[b.seat]
				return cmp.Or(cmp.Compare(x.Used, y.Used), cmp.Compare(x.Tokens, y.Tokens), cmp.Compare(a.pos, b.pos))
			})
		}
		for i, e := range entries {
			order[positions[i]] = e.seat
		}
	}
	return bands
}

// Band numbers belong to one weighing. A plan may concatenate several
// providers, nested groups and fallbacks, each with its own numbering.
func sameQuotaBand(a, b Weighed) bool {
	return a.QuotaBand != 0 && a.QuotaBand == b.QuotaBand && a.Routing == "" && b.Routing == "" &&
		a.Provider == b.Provider && a.Model == b.Model && a.Fixed == b.Fixed && a.Fast == b.Fast && a.Ultra == b.Ultra &&
		a.Fallback == b.Fallback && slices.Equal(a.Via, b.Via) && a.Sunk == nil && b.Sunk == nil &&
		(a.ResetPriority == nil) == (b.ResetPriority == nil)
}

func quotaBehind(order []Weighed, i int) bool {
	if i <= 0 || i >= len(order) {
		return false
	}
	first, prev := order[0], order[i]
	return first.Rest == nil && !first.Aside && first.Reserve == 0 && first.Busy == 0 && !first.CreditsLast &&
		sameQuotaBand(first, prev) && prev.Used-first.Used >= quotaSwitchPoints
}
