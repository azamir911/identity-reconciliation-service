package api

import (
	"bytes"
	"encoding/json"
	"net/http"

	"github.com/azamir911/identity-reconciliation-service/internal/application"
	"github.com/azamir911/identity-reconciliation-service/internal/domain"
)

// Handler serves HTTP for collect, update, and metrics.
type Handler struct {
	svc *application.Service
}

// NewHandler constructs an API handler.
func NewHandler(svc *application.Service) *Handler {
	return &Handler{svc: svc}
}

type collectJSON struct {
	ID      string   `json:"id"`
	Source  string   `json:"source"`
	Event   string   `json:"event"`
	UserIDs []string `json:"userIds"`
}

type updateJSON struct {
	ID      string   `json:"id"`
	UserIDs []string `json:"userIds"`
}

// Collect handles POST /collect — always 200; invalid body is ignored.
func (h *Handler) Collect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var raw collectJSON
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		w.WriteHeader(http.StatusOK)
		return
	}
	uids := make([]domain.UserID, len(raw.UserIDs))
	for i, u := range raw.UserIDs {
		uids[i] = domain.UserID(u)
	}
	rec, ok := domain.ValidCollect(
		domain.EventID(raw.ID),
		domain.Source(raw.Source),
		domain.EventType(raw.Event),
		uids,
	)
	if !ok {
		w.WriteHeader(http.StatusOK)
		return
	}
	h.svc.Collect(rec)
	w.WriteHeader(http.StatusOK)
}

// Update handles POST /update — always 200; invalid body is ignored.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var raw updateJSON
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		w.WriteHeader(http.StatusOK)
		return
	}
	if raw.ID == "" {
		w.WriteHeader(http.StatusOK)
		return
	}
	uids := make([]domain.UserID, len(raw.UserIDs))
	for i, u := range raw.UserIDs {
		uids[i] = domain.UserID(u)
	}
	if !domain.ValidUpdateUserIDs(uids) {
		w.WriteHeader(http.StatusOK)
		return
	}
	h.svc.Update(domain.EventID(raw.ID), uids)
	w.WriteHeader(http.StatusOK)
}

// Metrics handles GET /metrics.
func (h *Handler) Metrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	m := h.svc.Metrics()
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(m); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}
