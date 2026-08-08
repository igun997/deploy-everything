package easypanel

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestPanelVersionReadsOpenAPIDocument(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/openapi.json" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "token" {
			t.Errorf("want auth header, got %q", got)
		}
		atomic.AddInt32(&calls, 1)
		// Trimmed shape of the real document.
		_, _ = w.Write([]byte(`{"openapi":"3.1.1","info":{"title":"Easypanel API","version":"2.33.0"},"paths":{}}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "token")
	ver, err := c.PanelVersion(context.Background())
	if err != nil {
		t.Fatalf("PanelVersion: %v", err)
	}
	if ver.Major != 2 || ver.Minor != 33 || ver.Patch != 0 {
		t.Fatalf("want 2.33.0, got %s", ver)
	}

	// Second call is served from cache.
	if _, err := c.PanelVersion(context.Background()); err != nil {
		t.Fatalf("cached PanelVersion: %v", err)
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Errorf("want 1 HTTP call, got %d", got)
	}
}

func TestPanelVersionErrorsWithoutVersionField(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"info":{}}`))
	}))
	defer srv.Close()

	if _, err := NewClient(srv.URL, "token").PanelVersion(context.Background()); err == nil {
		t.Fatal("want error when info.version is missing")
	}
}

func TestLogAggregationNilWhenUnconfigured(t *testing.T) {
	// An unconfigured panel answers logs.getSettings with a null payload.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/trpc/"+RouteLogsGetSettings {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"json":null}`))
	}))
	defer srv.Close()

	settings, err := NewClient(srv.URL, "token").LogAggregation(context.Background())
	if err != nil {
		t.Fatalf("LogAggregation: %v", err)
	}
	if settings != nil {
		t.Fatalf("want nil settings, got %+v", settings)
	}
}

func TestLogAggregationReportsEnabledSettings(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"json":{"enabled":true,"retentionType":"days","retentionValue":7}}`))
	}))
	defer srv.Close()

	settings, err := NewClient(srv.URL, "token").LogAggregation(context.Background())
	if err != nil {
		t.Fatalf("LogAggregation: %v", err)
	}
	if settings == nil || !settings.Enabled || settings.RetentionType != "days" || settings.RetentionValue != 7 {
		t.Fatalf("unexpected settings: %+v", settings)
	}
}

func TestIsLogStoreUnreachable(t *testing.T) {
	// The panel reports its own failed fetch to Loki as BAD_REQUEST.
	unreachable := []string{"fetch failed", "Loki HTTP 503", "Loki query failed", "connect ECONNREFUSED 10.0.1.4:3100"}
	for _, msg := range unreachable {
		err := error(&APIError{Code: "BAD_REQUEST", Status: 400, Message: msg})
		if !IsLogStoreUnreachable(err) {
			t.Errorf("want %q classified as log store failure", msg)
		}
	}

	other := []string{"Input validation failed", "Service not found."}
	for _, msg := range other {
		err := error(&APIError{Code: "BAD_REQUEST", Status: 400, Message: msg})
		if IsLogStoreUnreachable(err) {
			t.Errorf("did not expect %q classified as log store failure", msg)
		}
	}

	if IsLogStoreUnreachable(errors.New("fetch failed")) {
		t.Error("plain errors must not be classified as panel log store failures")
	}
}

func TestIsNotFound(t *testing.T) {
	// The panel answers NOT_FOUND for a missing service and for one whose type
	// does not match the route namespace.
	if !IsNotFound(error(&APIError{Code: "NOT_FOUND", Status: 404, Message: "Service not found."})) {
		t.Error("want NOT_FOUND classified as not found")
	}
	// Status alone is enough: some proxies drop the code.
	if !IsNotFound(error(&APIError{Status: 404, Message: "Service not found."})) {
		t.Error("want status 404 classified as not found")
	}
	if IsNotFound(error(&APIError{Code: "BAD_REQUEST", Status: 400, Message: "Service already exists."})) {
		t.Error("did not expect BAD_REQUEST classified as not found")
	}
	if IsNotFound(errors.New("Service not found.")) {
		t.Error("plain errors must not be classified as panel NOT_FOUND")
	}
}
