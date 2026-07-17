// Package infrastructure holds the in-memory bipartite graph, component labels,
// per-component aggregates, and incremental global metrics.
//
// Collect: create-only. If an event id already exists, the call is a no-op (no
// overwrite, no index or metric changes).
//
// Update: replaces the event’s entire userIds slice; it does not merge with or
// append to the previous list. Indexes are updated by removing the event from
// each old userId bucket and adding it to each new one.
package infrastructure

import (
	"sync"

	"github.com/azamir911/identity-reconciliation-service/internal/domain"
)

// ComponentStats aggregates per logical user for incremental global metrics.
type ComponentStats struct {
	DisplayCount   int
	BuyCount       int
	WebpageCount   int
	AppscreenCount int
}

// Store is the authoritative in-memory bipartite model and derived metrics.
type Store struct {
	mu sync.RWMutex

	events          map[domain.EventID]domain.EventRecord
	byUser          map[domain.UserID]map[domain.EventID]struct{}
	eventComponent  map[domain.EventID]int64
	components      map[int64]ComponentStats
	nextComponentID int64

	metrics domain.GlobalMetrics
}

// NewStore returns an empty store with initialized maps.
func NewStore() *Store {
	return &Store{
		events:          make(map[domain.EventID]domain.EventRecord),
		byUser:          make(map[domain.UserID]map[domain.EventID]struct{}),
		eventComponent:  make(map[domain.EventID]int64),
		components:      make(map[int64]ComponentStats),
		nextComponentID: 1,
	}
}

// Metrics returns a copy of current global metrics (O(1)).
func (s *Store) Metrics() domain.GlobalMetrics {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.metrics
}

// Collect inserts a new event and reconciles metrics. If rec.ID already exists,
// returns immediately: duplicate collects are ignored (silent at the API; here
// a cheap map lookup with no writes).
func (s *Store) Collect(rec domain.EventRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.events[rec.ID]; exists {
		return
	}
	s.events[rec.ID] = rec
	s.addEventToByUser(rec.ID, rec.UserIDs)
	seed := map[domain.EventID]struct{}{rec.ID: {}}
	s.rebuildRegion(s.expandRebuildSet(seed))
}

// Update replaces the event’s userIds with newUserIDs (full list replacement).
// Flow: oldReach (BFS before index change) → apply replacement in events + byUser
// → newReach (BFS after) → seed = union → rebuildSet = expandRebuildSet(seed)
// → rebuildRegion(rebuildSet). Unknown event ids are a no-op at the caller.
func (s *Store) Update(id domain.EventID, newUserIDs []domain.UserID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.events[id]
	if !ok {
		return
	}

	oldReach := s.reachableEvents(id)

	oldUsers := append([]domain.UserID(nil), rec.UserIDs...)
	s.removeEventFromByUser(id, oldUsers)
	rec.UserIDs = append([]domain.UserID(nil), newUserIDs...)
	s.events[id] = rec
	s.addEventToByUser(id, newUserIDs)

	newReach := s.reachableEvents(id)

	seed := unionEventSets(oldReach, newReach)
	s.rebuildRegion(s.expandRebuildSet(seed))
}

func unionEventSets(a, b map[domain.EventID]struct{}) map[domain.EventID]struct{} {
	out := make(map[domain.EventID]struct{}, len(a)+len(b))
	for e := range a {
		out[e] = struct{}{}
	}
	for e := range b {
		out[e] = struct{}{}
	}
	return out
}

func (s *Store) addEventToByUser(e domain.EventID, users []domain.UserID) {
	for _, u := range users {
		m := s.byUser[u]
		if m == nil {
			m = make(map[domain.EventID]struct{})
			s.byUser[u] = m
		}
		m[e] = struct{}{}
	}
}

func (s *Store) removeEventFromByUser(e domain.EventID, users []domain.UserID) {
	for _, u := range users {
		m := s.byUser[u]
		if m == nil {
			continue
		}
		delete(m, e)
		if len(m) == 0 {
			delete(s.byUser, u)
		}
	}
}

// reachableEvents returns all event ids in the same bipartite connected component
// as start in the current graph (event → userIds → byUser → events …).
// visited userIds avoid re-scanning the same user’s adjacency when multiple
// queued events share that userId.
func (s *Store) reachableEvents(start domain.EventID) map[domain.EventID]struct{} {
	out := make(map[domain.EventID]struct{})
	if _, ok := s.events[start]; !ok {
		return out
	}
	seenUser := make(map[domain.UserID]struct{})
	q := []domain.EventID{start}
	out[start] = struct{}{}
	for i := 0; i < len(q); i++ {
		e := q[i]
		rec := s.events[e]
		for _, u := range rec.UserIDs {
			if _, skip := seenUser[u]; skip {
				continue
			}
			seenUser[u] = struct{}{}
			for nb := range s.byUser[u] {
				if _, seen := out[nb]; seen {
					continue
				}
				out[nb] = struct{}{}
				q = append(q, nb)
			}
		}
	}
	return out
}

// expandRebuildSet turns a dirty seed (set of event ids) into the full rebuild
// region: every event that lies in a bipartite component which intersects the
// seed, evaluated on the current graph. Equivalently, for each seed event not
// already covered, add its full reachableEvents set; union the results. After
// an update, call this on the post-replacement graph so the region is closed
// under connectivity.
func (s *Store) expandRebuildSet(seed map[domain.EventID]struct{}) map[domain.EventID]struct{} {
	rebuild := make(map[domain.EventID]struct{})
	for e := range seed {
		if _, ok := s.events[e]; !ok {
			continue
		}
		if _, covered := rebuild[e]; covered {
			continue
		}
		comp := s.reachableEvents(e)
		for id := range comp {
			rebuild[id] = struct{}{}
		}
	}
	return rebuild
}

// rebuildRegion reconciles component labels and global metrics for rebuild.
//
// 1) Collect distinct old component ids among events in rebuild; for each id,
// subtract its ComponentStats from domain global metrics once and delete components[id].
//
// 2) Clear eventComponent[e] for every e in rebuild (old ids are invalid).
//
// 3) Partition rebuild into new components using bfsWithinRebuild (same graph,
// restricted to the rebuild set). For each part: allocate a new component id,
// aggregate stats from authoritative event rows, assign eventComponent, add
// stats to domain global metrics once.
func (s *Store) rebuildRegion(rebuild map[domain.EventID]struct{}) {
	seenOld := make(map[int64]struct{})
	var oldIDs []int64
	for e := range rebuild {
		cid, ok := s.eventComponent[e]
		if !ok {
			continue
		}
		if _, dup := seenOld[cid]; dup {
			continue
		}
		seenOld[cid] = struct{}{}
		oldIDs = append(oldIDs, cid)
	}

	for _, cid := range oldIDs {
		st := s.components[cid]
		s.removeComponentFromGlobal(st)
		delete(s.components, cid)
	}
	for e := range rebuild {
		delete(s.eventComponent, e)
	}

	placed := make(map[domain.EventID]struct{})
	for e := range rebuild {
		if _, ok := placed[e]; ok {
			continue
		}
		members := s.bfsWithinRebuild(e, rebuild)
		for _, id := range members {
			placed[id] = struct{}{}
		}
		cid := s.allocComponentID()
		st := s.aggregateStats(members)
		s.components[cid] = st
		for _, id := range members {
			s.eventComponent[id] = cid
		}
		s.addComponentToGlobal(st)
	}
}

func (s *Store) bfsWithinRebuild(start domain.EventID, rebuild map[domain.EventID]struct{}) []domain.EventID {
	var out []domain.EventID
	seenEvt := map[domain.EventID]struct{}{start: {}}
	seenUser := make(map[domain.UserID]struct{})
	q := []domain.EventID{start}
	for i := 0; i < len(q); i++ {
		e := q[i]
		out = append(out, e)
		rec := s.events[e]
		for _, u := range rec.UserIDs {
			if _, skip := seenUser[u]; skip {
				continue
			}
			seenUser[u] = struct{}{}
			for nb := range s.byUser[u] {
				if _, in := rebuild[nb]; !in {
					continue
				}
				if _, ok := seenEvt[nb]; ok {
					continue
				}
				seenEvt[nb] = struct{}{}
				q = append(q, nb)
			}
		}
	}
	return out
}

func (s *Store) aggregateStats(events []domain.EventID) ComponentStats {
	var st ComponentStats
	for _, e := range events {
		rec := s.events[e]
		switch rec.Type {
		case domain.TypeDisplay:
			st.DisplayCount++
		case domain.TypeBuy:
			st.BuyCount++
		}
		switch rec.Source {
		case domain.SourceWebpage:
			st.WebpageCount++
		case domain.SourceAppscreen:
			st.AppscreenCount++
		}
	}
	return st
}

func (s *Store) addComponentToGlobal(st ComponentStats) {
	s.metrics.UniqueUsers++
	if domain.IsBouncedUser(st.DisplayCount, st.BuyCount) {
		s.metrics.BouncedUsers++
	}
	if domain.IsCrossDeviceUser(st.WebpageCount, st.AppscreenCount) {
		s.metrics.CrossDeviceUsers++
	}
}

func (s *Store) removeComponentFromGlobal(st ComponentStats) {
	s.metrics.UniqueUsers--
	if domain.IsBouncedUser(st.DisplayCount, st.BuyCount) {
		s.metrics.BouncedUsers--
	}
	if domain.IsCrossDeviceUser(st.WebpageCount, st.AppscreenCount) {
		s.metrics.CrossDeviceUsers--
	}
}

func (s *Store) allocComponentID() int64 {
	id := s.nextComponentID
	s.nextComponentID++
	return id
}
