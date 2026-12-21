package opensearch_client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestMaxResponseSizeEnforced pins that a response over the cap fails as
// ErrTooLarge (via the sentinel), and that the cap does not fire when the
// response is under it or when the cap is 0 (no limit).
func TestMaxResponseSizeEnforced(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"version":{"number":"2.19.0","distribution":"opensearch"},"cluster_name":"c"}`))
	}))
	defer srv.Close()

	t.Run("over cap", func(t *testing.T) {
		c := newTestClient(t, srv.URL, func(cfg *Config) { cfg.MaxResponseSize = 10 })
		_, err := c.ClusterVersion(context.Background())
		if !errors.Is(err, ErrResponseTooLarge) {
			t.Fatalf("err = %v; want ErrResponseTooLarge", err)
		}
		if got := Classify(err); got != ErrTooLarge {
			t.Errorf("Classify = %q; want too_large", got)
		}
	})

	t.Run("under cap", func(t *testing.T) {
		c := newTestClient(t, srv.URL, func(cfg *Config) { cfg.MaxResponseSize = 1 << 20 })
		v, err := c.ClusterVersion(context.Background())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if v.String() != "2.19.0" {
			t.Errorf("version = %v; want 2.19.0", v)
		}
	})

	t.Run("no cap", func(t *testing.T) {
		c := newTestClient(t, srv.URL, nil) // MaxResponseSize 0 = unset
		if _, err := c.ClusterVersion(context.Background()); err != nil {
			t.Fatalf("unexpected error with no cap: %v", err)
		}
	})
}
