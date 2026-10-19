package routing

import (
	"context"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/deivi/api-gateway/internal/catalog"
)

func weighted(id, pattern string, weight int, methods ...string) catalog.Route {
	r := route(pattern, methods...)
	r.ID, r.Weight = id, weight
	return r
}

// seeded makes the draws of tbl reproducible.
func seeded(tbl *Table) *Table {
	tbl.intn = rand.New(rand.NewPCG(1, 2)).IntN //nolint:gosec // reproducible draws; the weight split is not a secret
	return tbl
}

func draws(tbl *Table, method, path string, n int) map[string]int {
	got := map[string]int{}
	for range n {
		r, ok := tbl.Lookup(method, "", path)
		if !ok {
			got[""]++
			continue
		}
		got[r.ID]++
	}
	return got
}

func TestCA_02_1_SplitByWeight(t *testing.T) {
	// Same prefix from two services, like the v2 of fuente §9.5; a longer prefix still wins first.
	tbl := seeded(NewTable(1, []catalog.Route{
		weighted("v1", "/api/v1/orders", 95), weighted("v2", "/api/v1/orders", 5), weighted("deep", "/api/v1/orders/admin", 100),
	}))
	got := draws(tbl, "GET", "/api/v1/orders/42", 10000)
	for id, want := range map[string]float64{"v1": 95, "v2": 5} {
		if pct := float64(got[id]) / 100; pct < want-2 || pct > want+2 {
			t.Errorf("%s got %.2f%%, want %v%% ± 2", id, pct, want)
		}
	}
	if got["deep"] != 0 || got[""] != 0 {
		t.Errorf("draws went elsewhere: %v", got)
	}
}

func TestCA_02_1_OnlyTheSamePatternCompetes(t *testing.T) {
	// C-05: the names of the placeholders do not count, the shape of the pattern does.
	tbl := seeded(NewTable(1, []catalog.Route{weighted("a", "/u/{id}", 50), weighted("b", "/u/{userId}", 50)}))
	if got := draws(tbl, "GET", "/u/1", 1000); got["a"] < 400 || got["b"] < 400 {
		t.Errorf("same pattern must split: %v", got)
	}
	// C-07: the trailing slash does not count, the text after a placeholder does.
	tbl = seeded(NewTable(1, []catalog.Route{weighted("a", "/u/{id}", 50), weighted("b", "/u/{id}/", 50)}))
	if got := draws(tbl, "GET", "/u/1", 1000); got["a"] < 400 || got["b"] < 400 {
		t.Errorf("a trailing slash is the same pattern: %v", got)
	}
	tbl = seeded(NewTable(1, []catalog.Route{weighted("a", "/u/{id}", 50), weighted("b", "/u/{id}.pdf", 50)}))
	if got := draws(tbl, "GET", "/u/1.pdf", 1000); got["b"] != 1000 {
		t.Errorf("/u/{id}.pdf is another pattern: %v", got)
	}
	// Same static prefix, different pattern: the more specific one takes everything it matches (H-50).
	tbl = seeded(NewTable(1, []catalog.Route{weighted("a", "/u/{id}", 50), weighted("b", "/u/{x}/y", 50)}))
	if got := draws(tbl, "GET", "/u/1/y", 1000); got["b"] != 1000 {
		t.Errorf("most specific pattern must win: %v", got)
	}
	if got := draws(tbl, "GET", "/u/1", 1000); got["a"] != 1000 {
		t.Errorf("/u/{id} must keep the rest: %v", got)
	}
	// A group split by weight keeps working when another pattern with the same prefix sits between its routes.
	tbl = seeded(NewTable(1, []catalog.Route{
		weighted("v1", "/u/{id}", 50), weighted("o", "/u/{id}/orders", 50), weighted("v2", "/u/{id}", 50),
	}))
	if got := draws(tbl, "GET", "/u/1", 1000); got["v1"] == 0 || got["v2"] == 0 || got["o"] != 0 {
		t.Errorf("both versions of /u/{id} must get traffic and only them: %v", got)
	}
	if got := draws(tbl, "GET", "/u/1/orders", 1000); got["o"] != 1000 {
		t.Errorf("/u/{id}/orders: %v", got)
	}
}

func TestCA_02_1_GroupSurvivesInterleavedPrefix(t *testing.T) {
	// B-24: another prefix of the same length between the two versions must not split the group, whatever
	// the order of the input or the ids (H-53: a sort by id, or a group by length, must fail this).
	routes := []catalog.Route{
		weighted("a", "/api/v1/users", 50), weighted("b", "/api/v1/items", 50), weighted("c", "/api/v1/users", 50),
	}
	for _, order := range [][]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		in := []catalog.Route{routes[order[0]], routes[order[1]], routes[order[2]]}
		tbl := seeded(NewTable(1, in))
		if got := draws(tbl, "GET", "/api/v1/users", 1000); got["a"] < 400 || got["c"] < 400 || got["b"] != 0 || got[""] != 0 {
			t.Errorf("order %v, users: %v", order, got)
		}
		if got := draws(tbl, "GET", "/api/v1/items", 1000); got["b"] != 1000 {
			t.Errorf("order %v, items: %v", order, got)
		}
	}
}

func TestCA_02_2_ZeroWeightGetsNothing(t *testing.T) {
	tbl := NewTable(1, []catalog.Route{weighted("on", "/a", 1), weighted("off", "/a", 0)})
	if got := draws(tbl, "GET", "/a", 2000); got["off"] != 0 || got["on"] != 2000 {
		t.Fatalf("got %v", got)
	}
}

func TestCA_02_3_ZeroSumUsesOldest(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	older, newer, tie := weighted("b-older", "/a", 0), weighted("a-newer", "/a", 0), weighted("a-tie", "/a", 0)
	older.CreatedAt, newer.CreatedAt, tie.CreatedAt = t0, t0.Add(time.Second), t0
	tbl := NewTable(1, []catalog.Route{newer, older})
	if got := draws(tbl, "GET", "/a", 100); got["b-older"] != 100 {
		t.Errorf("oldest created_at must win: %v", got)
	}
	// Same created_at: the lower id wins.
	tbl = NewTable(1, []catalog.Route{newer, older, tie})
	if got := draws(tbl, "GET", "/a", 100); got["a-tie"] != 100 {
		t.Errorf("tie must go to the lower id: %v", got)
	}
	// A lone route with weight 0 still answers: the sum of its group is 0.
	if _, ok := NewTable(1, []catalog.Route{weighted("x", "/a", 0)}).Lookup("GET", "", "/a"); !ok {
		t.Error("lone zero-weight route must answer")
	}
}

func TestCA_02_4_SplitOnlyAmongMethodMatches(t *testing.T) {
	tbl := seeded(NewTable(1, []catalog.Route{
		weighted("v1", "/a", 99, "GET"), weighted("v2", "/a", 1, "GET", "POST"),
	}))
	if got := draws(tbl, "POST", "/a", 1000); got["v2"] != 1000 {
		t.Fatalf("POST must go only to v2: %v", got)
	}
	// The method filter also comes before the zero-sum rule: the oldest route that accepts the method.
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	old, young := weighted("old", "/a", 0, "GET"), weighted("young", "/a", 0, "POST")
	old.CreatedAt, young.CreatedAt = t0, t0.Add(time.Hour)
	if got := draws(NewTable(1, []catalog.Route{old, young}), "POST", "/a", 10); got["young"] != 10 {
		t.Fatalf("got %v", got)
	}
}

func TestCA_02_5_NewWeightAppliesOnNextLookup(t *testing.T) {
	version, v1, v2 := int64(1), 100, 0
	rl := NewReloader(func(context.Context) (int64, []catalog.Route, error) {
		return version, []catalog.Route{weighted("v1", "/a", v1), weighted("v2", "/a", v2)}, nil
	})
	if err := rl.Reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := draws(rl.Current(), "GET", "/a", 100); got["v1"] != 100 {
		t.Fatalf("before: %v", got)
	}
	version, v1, v2 = 2, 0, 100 // what an admin weight change does: a new version, rebuilt before answering
	if err := rl.Reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := draws(rl.Current(), "GET", "/a", 100); got["v2"] != 100 {
		t.Fatalf("after: %v", got)
	}
}
