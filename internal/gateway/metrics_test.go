package gateway

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/a1383n/bandar/internal/cache"
	"github.com/a1383n/bandar/internal/telemetry"
)

func TestDashboardCoverage(t *testing.T) {
	metrics := new(cache.RepositoryMetrics)
	metrics.Up.Store(1)
	h := Handler{Engine: new(cache.Engine), Usage: func() int64 { return 3 }, Repositories: map[string]cache.Repository{"demo": {Identity: "private-origin", Metrics: metrics}}}
	h.Monitor.Data = t.TempDir()
	h.Monitor.snapshot.Store(&telemetry.Snapshot{Repos: map[string]telemetry.Inventory{"private-origin": {Count: 2, Bytes: 6}}, Blobs: 1, Saved: 3})
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/healthz", nil))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	body := w.Body.String()
	if !strings.Contains(body, `bandar_http_responses_total{method="GET",status="200"} 1`) || strings.Contains(body, "private-origin") {
		t.Fatal("incorrect HTTP labels or leaked identity")
	}
	data, err := os.ReadFile("../../monitoring/bandar.json")
	if err != nil {
		t.Fatal(err)
	}
	var dashboard struct {
		Panels []struct{ Targets []struct{ Expr string } }
	}
	if err = json.Unmarshal(data, &dashboard); err != nil {
		t.Fatal(err)
	}
	series := map[string]bool{}
	for _, match := range regexp.MustCompile(`(?m)^# TYPE (bandar_\w+) (\w+)$`).FindAllStringSubmatch(body, -1) {
		key := match[1]
		if !strings.Contains(body, "# HELP "+key+" ") {
			t.Error("no HELP", key)
		}
		if match[2] == "histogram" {
			key += "_bucket"
		}
		series[key] = false
	}
	if len(series) < 51 {
		t.Fatal("missing series", len(series))
	}
	metric := regexp.MustCompile(`bandar_\w+`)
	for _, panel := range dashboard.Panels {
		for _, target := range panel.Targets {
			for _, key := range metric.FindAllString(target.Expr, -1) {
				if _, ok := series[key]; !ok && !strings.Contains(body, "\n"+key+"{") && !strings.Contains(body, "\n"+key+" ") {
					t.Error("unknown dashboard series", key)
				}
				series[key] = true
			}
		}
	}
	for key, used := range series {
		if !used {
			t.Error("missing panel", key)
		}
	}
}
