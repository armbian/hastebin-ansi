package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/armbian/ansi-hastebin/config"
	"github.com/stretchr/testify/require"
)

type testStorage struct {
	closed     atomic.Int32
	cleanups   atomic.Int32
	cleanupErr error
}

func (*testStorage) Get(string, bool) (string, error) { return "", errors.New("not found") }
func (*testStorage) Set(string, string, bool) error   { return nil }
func (s *testStorage) Close() error                   { s.closed.Add(1); return nil }
func (s *testStorage) CleanupExpired() (int, error)   { s.cleanups.Add(1); return 1, s.cleanupErr }

type testKeyGenerator struct{}

func (testKeyGenerator) Generate(int) string { return "testkey" }

func newTestServer(t *testing.T, cfg *config.Config) *Server {
	t.Helper()
	s := NewServer(cfg, &testStorage{}, testKeyGenerator{})
	s.RegisterRoutes()
	t.Cleanup(func() { s.Shutdown(context.Background()) })
	return s
}

func TestServerRoutes(t *testing.T) {
	for _, tc := range []struct{ name, path, contentType, body string }{
		{"health", "/health", "", ""},
		{"config", "/api/config", "application/json", `"delete_after_enabled":true`},
		{"index", "/", "text/html", "<!doctype html>"},
		{"paste fallback", "/example.yaml", "text/html", "<!doctype html>"},
		{"module", "/api.js", "javascript", "export"},
		{"stylesheet", "/application.css", "text/css", ":root"},
		{"default theme", "/theme.css", "text/css", "Solarized"},
		{"metrics", "/metrics", "text/plain", "go_goroutines"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := &config.Config{DeleteAfter: config.DeleteAfterConfig{Enable: true}}
			s := newTestServer(t, cfg)
			rec := httptest.NewRecorder()
			s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			require.Equal(t, http.StatusOK, rec.Code)
			if tc.contentType != "" {
				require.Contains(t, rec.Header().Get("Content-Type"), tc.contentType)
			}
			require.Contains(t, rec.Body.String(), tc.body)
			require.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
			require.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"))
			require.Equal(t, "strict-origin-when-cross-origin", rec.Header().Get("Referrer-Policy"))
		})
	}
}

func TestRateLimitProxyTrust(t *testing.T) {
	for _, tc := range []struct {
		name      string
		trusted   int
		forwarded []string
		statuses  []int
	}{
		{"ignores spoofed forwarding", 0, []string{"198.51.100.1", "198.51.100.2"}, []int{200, 429}},
		{"trusted proxy separates clients", 1, []string{"198.51.100.1", "198.51.100.2"}, []int{200, 200}},
		{"trusted proxy same client", 1, []string{"198.51.100.1", "198.51.100.1"}, []int{200, 429}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := &config.Config{RateLimiting: config.RateLimitingConfig{Enable: true, Limit: 1, Window: 60, TrustedProxyCount: tc.trusted}}
			s := newTestServer(t, cfg)
			for i, xff := range tc.forwarded {
				req := httptest.NewRequest(http.MethodGet, "/health", nil)
				req.RemoteAddr = "192.0.2.1:1234"
				req.Header.Set("X-Forwarded-For", xff)
				rec := httptest.NewRecorder()
				s.mux.ServeHTTP(rec, req)
				require.Equal(t, tc.statuses[i], rec.Code)
			}
		})
	}
}

func TestCleanupLoop(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{{"success", nil}, {"error is retried", errors.New("cleanup failed")}} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := NewServer(&config.Config{}, &testStorage{}, testKeyGenerator{})
				cleaner := &testStorage{cleanupErr: tc.err}
				done := make(chan struct{})
				go func() { defer close(done); s.cleanupLoop(cleaner) }()
				synctest.Wait()
				require.EqualValues(t, 1, cleaner.cleanups.Load())
				time.Sleep(10 * time.Minute)
				synctest.Wait()
				require.EqualValues(t, 2, cleaner.cleanups.Load())
				s.Shutdown(context.Background())
				synctest.Wait()
				select {
				case <-done:
				default:
					t.Fatal("cleanup loop did not stop")
				}
				time.Sleep(10 * time.Minute)
				synctest.Wait()
				require.EqualValues(t, 2, cleaner.cleanups.Load())
			})
		})
	}
}

func TestConfigDisabledByDefault(t *testing.T) {
	s := newTestServer(t, &config.Config{})
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	require.Equal(t, `{"delete_after_enabled":false}`, strings.TrimSpace(rec.Body.String()))
}

func TestShutdownDrainsRequestsBeforeClosingStorage(t *testing.T) {
	store := &testStorage{}
	s := NewServer(&config.Config{}, store, testKeyGenerator{})
	started, release, draining := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	s.server.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		if store.closed.Load() != 0 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	httpServer := httptest.NewUnstartedServer(s.server.Handler)
	httpServer.Config = s.server
	httpServer.Start()
	t.Cleanup(httpServer.Close)
	t.Cleanup(func() { releaseOnce.Do(func() { close(release) }) })
	s.server.RegisterOnShutdown(func() { close(draining) })
	response := make(chan int, 1)
	go func() {
		client := httpServer.Client()
		client.Timeout = 5 * time.Second
		res, err := client.Get(httpServer.URL)
		if err != nil {
			response <- 0
			return
		}
		defer res.Body.Close()
		response <- res.StatusCode
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("request did not start")
	}
	stopped := make(chan struct{})
	go func() { s.Shutdown(context.Background()); close(stopped) }()
	select {
	case <-draining:
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown did not start")
	}
	require.Zero(t, store.closed.Load(), "active requests still need storage")
	releaseOnce.Do(func() { close(release) })
	require.Equal(t, http.StatusOK, <-response)
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown did not finish")
	}
	s.Shutdown(context.Background())
	require.EqualValues(t, 1, store.closed.Load(), "shutdown must be idempotent")
}

func TestThemeSelection(t *testing.T) {
	for _, tc := range []struct{ name, theme, body string }{
		{"solarized", "solarized", "Solarized"},
		{"classic", "classic", "Fira Code"},
		{"unknown falls back to default", "nope", "Solarized"},
		{"path traversal falls back to default", "../index", "Solarized"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := newTestServer(t, &config.Config{Theme: tc.theme})
			rec := httptest.NewRecorder()
			s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/theme.css", nil))
			require.Equal(t, http.StatusOK, rec.Code)
			require.Contains(t, rec.Header().Get("Content-Type"), "text/css")
			require.Contains(t, rec.Body.String(), tc.body)
		})
	}
}
