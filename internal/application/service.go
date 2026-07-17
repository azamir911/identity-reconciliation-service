package application

import (
	"github.com/azamir911/identity-reconciliation-service/internal/domain"
	"github.com/azamir911/identity-reconciliation-service/internal/infrastructure"
)

// Service provides the application layer entry points used by the API layer.
type Service struct {
	store *infrastructure.Store
}

// NewService returns a service backed by store.
func NewService(store *infrastructure.Store) *Service {
	return &Service{store: store}
}

// Collect persists a new event. Duplicate ids are no-ops at the store level.
func (s *Service) Collect(rec domain.EventRecord) {
	s.store.Collect(rec)
}

// Update replaces user ids for an existing event.
func (s *Service) Update(id domain.EventID, userIDs []domain.UserID) {
	s.store.Update(id, userIDs)
}

// Metrics returns current global metrics.
func (s *Service) Metrics() domain.GlobalMetrics {
	return s.store.Metrics()
}
