package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azamir911/identity-reconciliation-service/internal/application"
	"github.com/azamir911/identity-reconciliation-service/internal/infrastructure"
)

func newTestHandler() *Handler {
	s := infrastructure.NewStore()
	return NewHandler(application.NewService(s))
}

func TestCollectInvalidJSONStill200(t *testing.T) {
	h := newTestHandler()
	req := httptest.NewRequest(http.MethodPost, "/collect", strings.NewReader(`not json`))
	rr := httptest.NewRecorder()
	h.Collect(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("code %d", rr.Code)
	}
}

func TestCollectInvalidPayloadStill200(t *testing.T) {
	h := newTestHandler()
	body := `{"id":"","source":"webpage","event":"display","userIds":[]}`
	req := httptest.NewRequest(http.MethodPost, "/collect", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.Collect(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("code %d", rr.Code)
	}
}

func TestUpdateUnknownStill200(t *testing.T) {
	h := newTestHandler()
	body := `{"id":"nope","userIds":["u"]}`
	req := httptest.NewRequest(http.MethodPost, "/update", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.Update(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("code %d", rr.Code)
	}
}

func TestMetricsJSONShape(t *testing.T) {
	h := newTestHandler()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rr := httptest.NewRecorder()
	h.Metrics(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatal(rr.Code)
	}
	var out map[string]int
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"uniqueUsers", "bouncedUsers", "crossDeviceUsers"} {
		if _, ok := out[k]; !ok {
			t.Fatalf("missing %s: %v", k, out)
		}
	}
}

func TestCollectWrongMethod405(t *testing.T) {
	h := newTestHandler()
	req := httptest.NewRequest(http.MethodGet, "/collect", nil)
	rr := httptest.NewRecorder()
	h.Collect(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("code %d", rr.Code)
	}
}

func TestUpdateWrongMethod405(t *testing.T) {
	h := newTestHandler()
	req := httptest.NewRequest(http.MethodGet, "/update", nil)
	rr := httptest.NewRecorder()
	h.Update(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("code %d", rr.Code)
	}
}

func TestMetricsWrongMethod405(t *testing.T) {
	h := newTestHandler()
	req := httptest.NewRequest(http.MethodPost, "/metrics", nil)
	rr := httptest.NewRecorder()
	h.Metrics(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("code %d", rr.Code)
	}
}

func TestCollectEmptyUserIdStringSilentDrop(t *testing.T) {
	h := newTestHandler()
	body := `{"id":"e1","source":"webpage","event":"display","userIds":["u1",""]}`
	req := httptest.NewRequest(http.MethodPost, "/collect", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.Collect(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("code %d", rr.Code)
	}
	rr2 := httptest.NewRecorder()
	h.Metrics(rr2, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	var out map[string]int
	_ = json.Unmarshal(rr2.Body.Bytes(), &out)
	if out["uniqueUsers"] != 0 {
		t.Fatalf("expected no collect, got %+v", out)
	}
}

func TestUpdateEmptyUserIdStringSilentDrop(t *testing.T) {
	h := newTestHandler()
	post := httptest.NewRequest(http.MethodPost, "/collect", strings.NewReader(
		`{"id":"e1","source":"webpage","event":"display","userIds":["u1"]}`,
	))
	cr := httptest.NewRecorder()
	h.Collect(cr, post)
	m1 := httptest.NewRecorder()
	h.Metrics(m1, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	up := httptest.NewRequest(http.MethodPost, "/update", strings.NewReader(`{"id":"e1","userIds":["u1",""]}`))
	rr := httptest.NewRecorder()
	h.Update(rr, up)
	if rr.Code != http.StatusOK {
		t.Fatalf("code %d", rr.Code)
	}
	m2 := httptest.NewRecorder()
	h.Metrics(m2, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if m1.Body.String() != m2.Body.String() {
		t.Fatalf("metrics changed: %s vs %s", m1.Body.String(), m2.Body.String())
	}
}
