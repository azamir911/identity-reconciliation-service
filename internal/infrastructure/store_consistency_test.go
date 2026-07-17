package infrastructure

import (
	"fmt"
	"math/rand"
	"testing"

	"github.com/azamir911/identity-reconciliation-service/internal/domain"
)

// naiveGlobalMetrics recomputes GlobalMetrics from the current bipartite graph by
// full BFS partitioning (tests only). Caller must hold s.mu (RLock or Lock).
func naiveGlobalMetrics(s *Store) domain.GlobalMetrics {
	var m domain.GlobalMetrics
	seen := make(map[domain.EventID]struct{})
	for eid := range s.events {
		if _, ok := seen[eid]; ok {
			continue
		}
		comp := s.reachableEvents(eid)
		members := make([]domain.EventID, 0, len(comp))
		for id := range comp {
			seen[id] = struct{}{}
			members = append(members, id)
		}
		st := s.aggregateStats(members)
		m.UniqueUsers++
		if domain.IsBouncedUser(st.DisplayCount, st.BuyCount) {
			m.BouncedUsers++
		}
		if domain.IsCrossDeviceUser(st.WebpageCount, st.AppscreenCount) {
			m.CrossDeviceUsers++
		}
	}
	return m
}

// assertStoreInvariantsLocked checks structural consistency, connectivity vs
// labels, and parity with naiveGlobalMetrics. Caller must hold s.mu (RLock or Lock).
func assertStoreInvariantsLocked(t *testing.T, s *Store) {
	t.Helper()

	if len(s.eventComponent) != len(s.events) {
		t.Fatalf("len(eventComponent)=%d != len(events)=%d", len(s.eventComponent), len(s.events))
	}

	for eid := range s.events {
		cid, ok := s.eventComponent[eid]
		if !ok {
			t.Fatalf("event %q missing eventComponent", eid)
		}
		if _, ok := s.components[cid]; !ok {
			t.Fatalf("event %q references missing component id %d", eid, cid)
		}
	}
	for eid := range s.eventComponent {
		if _, ok := s.events[eid]; !ok {
			t.Fatalf("eventComponent has stale key %q", eid)
		}
	}

	refByCID := make(map[int64]int)
	for _, cid := range s.eventComponent {
		refByCID[cid]++
	}
	for cid := range s.components {
		if refByCID[cid] == 0 {
			t.Fatalf("components[%d] has no referencing event", cid)
		}
	}
	if len(s.components) != len(refByCID) {
		t.Fatalf("len(components)=%d != distinct labeled cids=%d", len(s.components), len(refByCID))
	}

	if s.metrics.UniqueUsers != len(s.components) {
		t.Fatalf("metrics.UniqueUsers=%d != len(components)=%d", s.metrics.UniqueUsers, len(s.components))
	}

	var partSum int
	for _, n := range refByCID {
		partSum += n
	}
	if partSum != len(s.events) {
		t.Fatalf("sum of event counts per component=%d != len(events)=%d", partSum, len(s.events))
	}

	assertConnectivityImpliesSameComponentID(t, s)

	naive := naiveGlobalMetrics(s)
	if naive != s.metrics {
		t.Fatalf("incremental metrics %+v != naive %+v", s.metrics, naive)
	}
}

// assertConnectivityImpliesSameComponentID: events in the same bipartite component
// share one eventComponent id.
func assertConnectivityImpliesSameComponentID(t *testing.T, s *Store) {
	t.Helper()
	seen := make(map[domain.EventID]struct{})
	for eid := range s.events {
		if _, ok := seen[eid]; ok {
			continue
		}
		comp := s.reachableEvents(eid)
		var want int64
		var first bool
		for id := range comp {
			seen[id] = struct{}{}
			cid := s.eventComponent[id]
			if !first {
				want = cid
				first = true
				continue
			}
			if cid != want {
				t.Fatalf("reachable set from %q has mixed component ids %d and %d", eid, want, cid)
			}
		}
	}
}

func assertStoreInvariants(t *testing.T, s *Store) {
	t.Helper()
	s.mu.RLock()
	defer s.mu.RUnlock()
	assertStoreInvariantsLocked(t, s)
}

// assertIncrementalMatchesNaive is an alias for the full invariant suite (includes naive parity).
func assertIncrementalMatchesNaive(t *testing.T, s *Store) {
	t.Helper()
	assertStoreInvariants(t, s)
}

// TestDeterministicWorkloadIncrementalMatchesNaive runs collects/updates that merge,
// split, bridge-cut, and re-merge; checks invariants after every mutation.
func TestDeterministicWorkloadIncrementalMatchesNaive(t *testing.T) {
	s := NewStore()

	step := func(name string, fn func()) {
		t.Helper()
		fn()
		assertStoreInvariants(t, s)
		t.Log("ok:", name)
	}

	step("chain", func() {
		s.Collect(mustRec("e1", "webpage", "display", "a"))
		s.Collect(mustRec("e2", "webpage", "display", "a", "b"))
		s.Collect(mustRec("e3", "appscreen", "display", "b"))
	})

	step("diamond", func() {
		s.Collect(mustRec("T", "webpage", "display", "u1"))
		s.Collect(mustRec("L", "webpage", "display", "u1", "u2"))
		s.Collect(mustRec("R", "appscreen", "display", "u1", "u3"))
		s.Collect(mustRec("B", "webpage", "display", "u2", "u3"))
	})

	step("cut_bridge", func() {
		s.Update("B", []domain.UserID{"ux"})
	})

	step("merge_L_to_R_side", func() {
		s.Update("L", []domain.UserID{"u1", "u3"})
	})

	step("split_e2", func() {
		s.Update("e2", []domain.UserID{"z"})
	})

	step("buy_on_chain", func() {
		s.Collect(mustRec("buy-e1", "webpage", "buy", "a"))
	})
}

// TestRandomOpsMatchNaive exercises random valid collects/updates under a fixed seed.
func TestRandomOpsMatchNaive(t *testing.T) {
	r := rand.New(rand.NewSource(42))
	s := NewStore()
	sources := []domain.Source{domain.SourceWebpage, domain.SourceAppscreen}
	evTypes := []domain.EventType{domain.TypeDisplay, domain.TypeBuy}

	for step := 0; step < 300; step++ {
		existing := snapshotStoreEventIDs(s)

		tryUpdate := len(existing) > 0 && r.Intn(4) != 0
		if tryUpdate {
			id := existing[r.Intn(len(existing))]
			nu := randomUserIDs(r, 1, 4)
			s.Update(id, nu)
		} else {
			id := domain.EventID(fmt.Sprintf("e%d", r.Intn(12)))
			if storeHasEvent(s, id) {
				assertStoreInvariants(t, s)
				continue
			}
			src := sources[r.Intn(len(sources))]
			et := evTypes[r.Intn(len(evTypes))]
			uids := randomUserIDs(r, 1, 4)
			rec, ok := domain.ValidCollect(id, src, et, uids)
			if !ok {
				continue
			}
			s.Collect(rec)
		}

		assertStoreInvariants(t, s)
	}
}

func storeHasEvent(s *Store, id domain.EventID) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.events[id]
	return ok
}

func snapshotStoreEventIDs(s *Store) []domain.EventID {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.EventID, 0, len(s.events))
	for id := range s.events {
		out = append(out, id)
	}
	return out
}

func randomUserIDs(r *rand.Rand, minN, maxN int) []domain.UserID {
	n := minN + r.Intn(maxN-minN+1)
	out := make([]domain.UserID, n)
	for i := range out {
		out[i] = domain.UserID(fmt.Sprintf("u%d", r.Intn(10)))
	}
	return out
}
