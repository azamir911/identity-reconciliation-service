package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azamir911/identity-reconciliation-service/internal/application"
	"github.com/azamir911/identity-reconciliation-service/internal/domain"
	"github.com/azamir911/identity-reconciliation-service/internal/infrastructure"
)

func postJSON(h *Handler, path, body string) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	switch path {
	case "/collect":
		h.Collect(rr, req)
	case "/update":
		h.Update(rr, req)
	default:
		panic(path)
	}
	return rr
}

func getMetricsJSON(h *Handler) (domain.GlobalMetrics, int) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	h.Metrics(rr, req)
	var m domain.GlobalMetrics
	if rr.Code == http.StatusOK && rr.Body.Len() > 0 {
		_ = json.Unmarshal(rr.Body.Bytes(), &m)
	}
	return m, rr.Code
}

// Happy path: single collect, get, update userIds, get — metrics stay correct for one display-only user.
func TestHTTPHappyPath_CollectGetUpdateGet(t *testing.T) {
	h := NewHandler(application.NewService(infrastructure.NewStore()))

	postJSON(h, "/collect", `{"id":"evt-1","source":"webpage","event":"display","userIds":["u1"]}`)
	m1, code := getMetricsJSON(h)
	if code != http.StatusOK || m1 != (domain.GlobalMetrics{UniqueUsers: 1, BouncedUsers: 1, CrossDeviceUsers: 0}) {
		t.Fatalf("after collect: code=%d m=%+v", code, m1)
	}

	postJSON(h, "/update", `{"id":"evt-1","userIds":["u2"]}`)
	m2, code := getMetricsJSON(h)
	if code != http.StatusOK || m2 != (domain.GlobalMetrics{UniqueUsers: 1, BouncedUsers: 1, CrossDeviceUsers: 0}) {
		t.Fatalf("after update: code=%d m=%+v", code, m2)
	}
}

// Two collects isolate users; update merges — metrics must move through HTTP.
func TestHTTPIntegration_MergeProgressionThroughAPI(t *testing.T) {
	h := NewHandler(application.NewService(infrastructure.NewStore()))

	postJSON(h, "/collect", `{"id":"e1","source":"webpage","event":"display","userIds":["u1"]}`)
	postJSON(h, "/collect", `{"id":"e2","source":"appscreen","event":"display","userIds":["u2"]}`)
	m1, code := getMetricsJSON(h)
	if code != http.StatusOK || m1 != (domain.GlobalMetrics{UniqueUsers: 2, BouncedUsers: 2, CrossDeviceUsers: 0}) {
		t.Fatalf("after two collects: code=%d m=%+v", code, m1)
	}

	postJSON(h, "/update", `{"id":"e2","userIds":["u1"]}`)
	m2, code := getMetricsJSON(h)
	if code != http.StatusOK || m2 != (domain.GlobalMetrics{UniqueUsers: 1, BouncedUsers: 0, CrossDeviceUsers: 1}) {
		t.Fatalf("after merge update: code=%d m=%+v want unique=1 bounced=0 cross=1", code, m2)
	}
}

func TestHTTPInvalidSourceSilentDrop(t *testing.T) {
	h := NewHandler(application.NewService(infrastructure.NewStore()))
	postJSON(h, "/collect", `{"id":"e1","source":"invalid","event":"display","userIds":["u1"]}`)
	m, _ := getMetricsJSON(h)
	if m.UniqueUsers != 0 {
		t.Fatalf("expected no collect, got %+v", m)
	}
}

func TestHTTPInvalidEventSilentDrop(t *testing.T) {
	h := NewHandler(application.NewService(infrastructure.NewStore()))
	postJSON(h, "/collect", `{"id":"e1","source":"webpage","event":"purchase","userIds":["u1"]}`)
	m, _ := getMetricsJSON(h)
	if m.UniqueUsers != 0 {
		t.Fatalf("expected no collect, got %+v", m)
	}
}

func TestHTTPEmptyUserIdsCollectSilentDrop(t *testing.T) {
	h := NewHandler(application.NewService(infrastructure.NewStore()))
	postJSON(h, "/collect", `{"id":"e1","source":"webpage","event":"display","userIds":[]}`)
	m, _ := getMetricsJSON(h)
	if m.UniqueUsers != 0 {
		t.Fatalf("expected no collect, got %+v", m)
	}
}

func TestHTTPEmptyUserIdsUpdateSilentDrop(t *testing.T) {
	h := NewHandler(application.NewService(infrastructure.NewStore()))
	postJSON(h, "/collect", `{"id":"e1","source":"webpage","event":"display","userIds":["u1"]}`)
	m1, _ := getMetricsJSON(h)
	postJSON(h, "/update", `{"id":"e1","userIds":[]}`)
	m2, _ := getMetricsJSON(h)
	if m1 != m2 {
		t.Fatalf("metrics changed on invalid update: before %+v after %+v", m1, m2)
	}
}
