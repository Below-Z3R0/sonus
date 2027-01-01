package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Below-Z3R0/sonus/internal/jobs"
	"github.com/Below-Z3R0/sonus/internal/obs"
)

func TestRegisterMetricsExponeJSONYPrometheus(t *testing.T) {
	mux := http.NewServeMux()
	RegisterMetrics(mux, obs.Snapshot)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics: %d", rec.Code)
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"requests", "errors", "duration_ms", "latency", "rtf", "jobs"} {
		if _, ok := out[key]; !ok {
			t.Errorf("falta la clave %q", key)
		}
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/metrics/prometheus", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("prometheus: %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("content-type = %q", ct)
	}
	if !strings.Contains(rec.Body.String(), "sonus_http_requests_total") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestRegisterJobsExponeLaProfundidadDeCola(t *testing.T) {
	mux := http.NewServeMux()
	RegisterJobs(mux, jobs.New("", 7))
	if got := obs.Current().Jobs.Capacity; got != 7 {
		t.Fatalf("capacity = %d", got)
	}
}
