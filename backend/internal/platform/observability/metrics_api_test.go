package observability

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
)

func TestMetricsHandler(t *testing.T) {
	srv := httptest.NewServer(MetricsHandler())
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatal(err, resp)
	}
	_ = resp.Body.Close()
}

func TestMetricsMiddleware(t *testing.T) {
	r := chi.NewRouter()
	r.Use(MetricsMiddleware)
	r.Get("/x", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	ts := httptest.NewServer(r)
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/x")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
}

// A client chooses its method freely; each one it invents must not become a
// label value of its own.
func TestMetricsMiddleware_UnknownMethodsShareOneLabel(t *testing.T) {
	r := chi.NewRouter()
	r.Use(MetricsMiddleware)
	r.Get("/method-probe", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	ts := httptest.NewServer(r)
	defer ts.Close()

	for _, method := range []string{http.MethodGet, "PROBEA", "PROBEB", "PROBEC"} {
		req, err := http.NewRequest(method, ts.URL+"/method-probe", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
	}

	for _, family := range []string{"http_requests_total", "http_request_duration_seconds"} {
		methods := gatheredLabelValues(t, family, "method")
		for _, invented := range []string{"PROBEA", "PROBEB", "PROBEC"} {
			if methods[invented] {
				t.Errorf("%s has a series for the invented method %s", family, invented)
			}
		}
		if !methods[http.MethodGet] || !methods["other"] {
			t.Errorf("%s methods = %v, want GET and other", family, methods)
		}
	}
}

func gatheredLabelValues(t *testing.T, family, label string) map[string]bool {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]bool{}
	for _, mf := range families {
		if mf.GetName() != family {
			continue
		}
		for _, m := range mf.GetMetric() {
			for _, pair := range m.GetLabel() {
				if pair.GetName() == label {
					values[pair.GetValue()] = true
				}
			}
		}
	}
	return values
}

func TestRecorders(t *testing.T) {
	RecordSale("t1")
	RecordReturn("t1")
	RecordStockMovement("t1", "adj")
	RecordPaymentReceived("")
	RecordPosSessionEvent("", "open")
	RecordEntityQueryDuration("E", "list", time.Millisecond)
	RecordDomainEvent("sale.created")
	RecordHTTPServerError("/api/v1/foo")
	SetWebSocketClientCount(3)
	RecordFunctionDispatchDuration("f", time.Millisecond)
	RecordBackgroundJobFailure("j")
	RecordDBQuery("q", time.Millisecond, nil)
	RecordDBQuery("q2", time.Millisecond, errFake{})
}

type errFake struct{}

func (errFake) Error() string { return "e" }
