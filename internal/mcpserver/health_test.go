package mcpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLivenessOKInEveryReadinessState(t *testing.T) {
	// Liveness answers "is the process running", so it must not change with
	// readiness -- a liveness probe that failed during startup would restart the
	// container instead of letting the readiness probe delay traffic.
	for _, ready := range []bool{false, true} {
		h := &Health{}
		h.SetReady(ready)

		rec := httptest.NewRecorder()
		h.Mux().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/liveness", nil))
		if rec.Code != http.StatusOK {
			t.Errorf("ready=%v: status = %d; want 200", ready, rec.Code)
		}
		if got := rec.Body.String(); got != "alive" {
			t.Errorf("ready=%v: body = %q; want alive", ready, got)
		}
	}
}

func TestReadinessOKWhenReady(t *testing.T) {
	h := &Health{}
	h.SetReady(true)

	rec := httptest.NewRecorder()
	h.Mux().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/readiness", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d; want 200", rec.Code)
	}
}

func TestReadinessNotReadyBeforeStart(t *testing.T) {
	h := &Health{} // zero value: not ready

	rec := httptest.NewRecorder()
	h.Mux().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/readiness", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d; want 503", rec.Code)
	}
}

func TestTwoHealthValuesAreIndependent(t *testing.T) {
	// The reason readiness is not a package-level var: one ready instance must not
	// make an unrelated instance look ready.
	ready, idle := &Health{}, &Health{}
	ready.SetReady(true)

	rec := httptest.NewRecorder()
	idle.Mux().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/readiness", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("independent instance reported %d; want 503", rec.Code)
	}
}

func TestReadinessReportsNotReadyInBody(t *testing.T) {
	// The body is what a human reads while debugging a pod that will not take
	// traffic; "not ready" versus "ready" is the whole message.
	h := &Health{}
	rec := httptest.NewRecorder()
	h.Mux().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/readiness", nil))
	if got := rec.Body.String(); got != "not ready" {
		t.Errorf("body = %q; want %q", got, "not ready")
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("Content-Type = %q; want text/plain; charset=utf-8", ct)
	}
}

func TestUnknownPathIs404(t *testing.T) {
	h := &Health{}
	rec := httptest.NewRecorder()
	h.Mux().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d; want 404", rec.Code)
	}
}

func TestMuxIsFreshPerCall(t *testing.T) {
	// A shared mux would panic on the second registration, and runHTTP builds one
	// mux for the handlers plus one for the probes. Two calls must therefore both
	// work and neither must carry the other's routes.
	h := &Health{}
	first, second := h.Mux(), h.Mux()
	if first == second {
		t.Fatal("Mux returned the same mux twice; the second registration would panic")
	}

	second.HandleFunc("/only-on-second", func(http.ResponseWriter, *http.Request) {})
	rec := httptest.NewRecorder()
	first.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/only-on-second", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("route leaked between muxes: status = %d; want 404", rec.Code)
	}
}
