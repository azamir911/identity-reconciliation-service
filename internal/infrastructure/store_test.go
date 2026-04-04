package infrastructure

import (
	"testing"

	"github.com/azamir911/identity-reconciliation-service/internal/domain"
)

func mustRec(id, src, typ string, users ...string) domain.EventRecord {
	u := make([]domain.UserID, len(users))
	for i := range users {
		u[i] = domain.UserID(users[i])
	}
	r, ok := domain.ValidCollect(domain.EventID(id), domain.Source(src), domain.EventType(typ), u)
	if !ok {
		panic("valid collect")
	}
	return r
}

func TestCollectDuplicateIgnored(t *testing.T) {
	s := NewStore()
	s.Collect(mustRec("e1", "webpage", "display", "u1"))
	s.Collect(mustRec("e1", "appscreen", "buy", "u2"))
	m := s.Metrics()
	if m.UniqueUsers != 1 {
		t.Fatalf("unique users = %d", m.UniqueUsers)
	}
}

func TestMergeAndSplitMetrics(t *testing.T) {
	s := NewStore()
	s.Collect(mustRec("a", "webpage", "display", "u1"))
	s.Collect(mustRec("b", "webpage", "buy", "u1"))
	if m := s.Metrics(); m.UniqueUsers != 1 || m.BouncedUsers != 0 {
		t.Fatalf("after merge %+v", m)
	}
	s.Update("a", []domain.UserID{"u2"})
	if m := s.Metrics(); m.UniqueUsers != 2 {
		t.Fatalf("after split unique=%d", m.UniqueUsers)
	}
}

func TestBouncedAndCrossDevice(t *testing.T) {
	s := NewStore()
	s.Collect(mustRec("d1", "webpage", "display", "u1"))
	if m := s.Metrics(); m.BouncedUsers != 1 || m.CrossDeviceUsers != 0 {
		t.Fatalf("bounced %+v", m)
	}
	s.Collect(mustRec("d2", "appscreen", "display", "u1"))
	if m := s.Metrics(); m.BouncedUsers != 0 || m.CrossDeviceUsers != 1 {
		t.Fatalf("linked display + cross %+v", m)
	}
}

func TestUpdateUnknownNoop(t *testing.T) {
	s := NewStore()
	s.Update("missing", []domain.UserID{"x"})
	if m := s.Metrics(); m.UniqueUsers != 0 {
		t.Fatal(m)
	}
}

func TestUpdateMergesTwoLogicalUsers(t *testing.T) {
	s := NewStore()
	s.Collect(mustRec("a", "webpage", "display", "u1"))
	s.Collect(mustRec("b", "webpage", "display", "u2"))
	if m := s.Metrics(); m.UniqueUsers != 2 {
		t.Fatalf("want 2 unique got %+v", m)
	}
	s.Update("b", []domain.UserID{"u1"})
	if m := s.Metrics(); m.UniqueUsers != 1 {
		t.Fatalf("after merge want unique=1 got %+v", m)
	}
}

func TestBuySemanticsRemovesBounced(t *testing.T) {
	s := NewStore()
	s.Collect(mustRec("d", "webpage", "display", "u1"))
	if m := s.Metrics(); m.BouncedUsers != 1 {
		t.Fatalf("want bounced=1 got %+v", m)
	}
	s.Collect(mustRec("buy1", "webpage", "buy", "u1"))
	if m := s.Metrics(); m.BouncedUsers != 0 {
		t.Fatalf("want bounced=0 got %+v", m)
	}
}

func TestMultiHopChainSingleLogicalUser(t *testing.T) {
	s := NewStore()
	s.Collect(mustRec("e1", "webpage", "display", "id-a"))
	s.Collect(mustRec("e2", "webpage", "display", "id-a", "id-b"))
	s.Collect(mustRec("e3", "webpage", "display", "id-b"))
	if m := s.Metrics(); m.UniqueUsers != 1 {
		t.Fatalf("chain should be one component, got %+v", m)
	}
}

func TestUpdateReplacesFullUserIdsNotAppend(t *testing.T) {
	s := NewStore()
	s.Collect(mustRec("e1", "webpage", "display", "u1", "u2"))
	s.Collect(mustRec("e2", "webpage", "display", "u1"))
	if m := s.Metrics(); m.UniqueUsers != 1 {
		t.Fatalf("setup: %+v", m)
	}
	s.Update("e1", []domain.UserID{"u3"})
	// If u1 were still on e1, e2 would stay linked to e1 → still 1 user.
	if m := s.Metrics(); m.UniqueUsers != 2 {
		t.Fatalf("e1 should only have u3; expect 2 users got %+v", m)
	}
}

// TestUpdateSplitsDiamondStress exercises oldReach (full diamond), replacement
// on the bridge event, newReach (singleton), expandRebuildSet (two components),
// and rebuildRegion debit/credit across a non-trivial split.
//
//        T (u1)
//       / \
//   L u1,u2 R u1,u3
//       \ /
//        B u2,u3  →  update B to [ux] only
//
// Before: one component {T,L,R,B}. After: {T,L,R} and {B}; uniqueUsers 1→2.
func TestUpdateSplitsDiamondStress(t *testing.T) {
	s := NewStore()
	s.Collect(mustRec("T", "webpage", "display", "u1"))
	s.Collect(mustRec("L", "webpage", "display", "u1", "u2"))
	s.Collect(mustRec("R", "appscreen", "display", "u1", "u3"))
	s.Collect(mustRec("B", "webpage", "display", "u2", "u3"))
	if m := s.Metrics(); m.UniqueUsers != 1 || m.CrossDeviceUsers != 1 {
		t.Fatalf("setup diamond want unique=1 cross=1 got %+v", m)
	}
	s.Update("B", []domain.UserID{"ux"})
	if m := s.Metrics(); m.UniqueUsers != 2 || m.CrossDeviceUsers != 1 {
		t.Fatalf("after bridge cut want unique=2 cross=1 (L+R still cross) got %+v", m)
	}
}
