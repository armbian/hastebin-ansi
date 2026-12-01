package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/stretchr/testify/require"
)

type mockStorage struct {
	data map[string]string
	err  error
}

func (m *mockStorage) Get(key string, _ bool) (string, error) {
	val, exists := m.data[key]
	if !exists {
		return "", fmt.Errorf("not found")
	}
	return val, nil
}

func (m *mockStorage) Set(key, value string, _ bool) error {
	if m.err != nil {
		return m.err
	}
	m.data[key] = value
	return nil
}

func (m *mockStorage) Close() error {
	return nil
}

type mockKeyGenerator struct {
	fixedKey string
}

func (m *mockKeyGenerator) Generate(_ int) string {
	return m.fixedKey
}

func setupHandler() *DocumentHandler {
	store := &mockStorage{data: make(map[string]string)}
	keyGen := &mockKeyGenerator{fixedKey: "test123"}
	return NewDocumentHandler(6, 1024, store, keyGen)
}

func sendRequest(handler http.Handler, method, path string, body io.Reader) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestHandlePost(t *testing.T) {
	handler := setupHandler()
	router := chi.NewRouter()
	handler.RegisterRoutes(router)

	body := bytes.NewBufferString("test content")
	resp := sendRequest(router, http.MethodPost, "/documents", body)

	require.Equal(t, http.StatusOK, resp.Code)

	var responseData map[string]string
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&responseData))
	require.Equal(t, "test123", responseData["key"])
}

func TestHandleGet_NotFound(t *testing.T) {
	handler := setupHandler()
	router := chi.NewRouter()
	handler.RegisterRoutes(router)

	resp := sendRequest(router, http.MethodGet, "/documents/unknown", nil)

	require.Equal(t, http.StatusNotFound, resp.Code)
}

func TestHandleGet_Found(t *testing.T) {
	handler := setupHandler()
	router := chi.NewRouter()
	handler.RegisterRoutes(router)

	// Add test document
	handler.Store.Set("test123", "stored content", false)

	resp := sendRequest(router, http.MethodGet, "/documents/test123", nil)

	require.Equal(t, http.StatusOK, resp.Code)

	var responseData map[string]string
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&responseData))
	require.Equal(t, "stored content", responseData["data"])

	// Test HEAD request
	resp = sendRequest(router, http.MethodHead, "/documents/test123", nil)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Empty(t, resp.Body.String())
}

func TestHandleRawGet_Found(t *testing.T) {
	handler := setupHandler()
	router := chi.NewRouter()
	handler.RegisterRoutes(router)

	// Add test document
	handler.Store.Set("test123", "raw data", false)

	resp := sendRequest(router, http.MethodGet, "/raw/test123", nil)

	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, "raw data", resp.Body.String())

	// Test HEAD request
	resp = sendRequest(router, http.MethodHead, "/raw/test123", nil)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Empty(t, resp.Body.String())
}

func TestHandleRawGet_NotFound(t *testing.T) {
	handler := setupHandler()
	router := chi.NewRouter()
	handler.RegisterRoutes(router)

	resp := sendRequest(router, http.MethodGet, "/raw/unknown", nil)

	require.Equal(t, http.StatusNotFound, resp.Code)
}

func TestHandlePutLog(t *testing.T) {
	handler := setupHandler()
	router := chi.NewRouter()
	handler.RegisterRoutes(router)

	body := bytes.NewBufferString("log entry")
	resp := sendRequest(router, http.MethodPut, "/log", body)

	require.Equal(t, http.StatusOK, resp.Code)
	require.Contains(t, resp.Body.String(), "https://")
	require.Contains(t, resp.Body.String(), "test123")
}

func TestHandlePutLog_ExceedsMaxLength(t *testing.T) {
	handler := NewDocumentHandler(6, 10, &mockStorage{data: make(map[string]string)}, &mockKeyGenerator{fixedKey: "test123"})
	router := chi.NewRouter()
	handler.RegisterRoutes(router)

	body := bytes.NewBufferString("this content is too long")
	resp := sendRequest(router, http.MethodPut, "/log", body)

	require.Equal(t, http.StatusRequestEntityTooLarge, resp.Code)
	require.Equal(t, "{\"message\": \"Document exceeds maximum length.\"}\n", resp.Body.String())
}

func TestHandlePost_ExceedsMaxLength(t *testing.T) {
	handler := NewDocumentHandler(6, 10, &mockStorage{data: make(map[string]string)}, &mockKeyGenerator{fixedKey: "test123"})
	router := chi.NewRouter()
	handler.RegisterRoutes(router)

	body := bytes.NewBufferString("this content is too long")
	resp := sendRequest(router, http.MethodPost, "/documents", body)

	require.Equal(t, http.StatusRequestEntityTooLarge, resp.Code)
	require.Equal(t, "{\"message\": \"Document exceeds maximum length.\"}\n", resp.Body.String())
}

func TestHandlePost_StorageFailure(t *testing.T) {
	store := &mockStorage{data: make(map[string]string), err: errors.New("storage unavailable")}
	handler := NewDocumentHandler(6, 1024, store, &mockKeyGenerator{fixedKey: "test123"})
	router := chi.NewRouter()
	handler.RegisterRoutes(router)

	resp := sendRequest(router, http.MethodPost, "/documents", bytes.NewBufferString("test content"))

	require.Equal(t, http.StatusInternalServerError, resp.Code)
	require.Empty(t, store.data)
}

type expiringStorage struct {
	mockStorage
	ttl    time.Duration
	ttlErr error
}

func (s *expiringStorage) SetWithDeleteAfter(key, value string, ttl time.Duration) error {
	if s.ttlErr != nil {
		return s.ttlErr
	}
	s.ttl = ttl
	return s.Set(key, value, false)
}

func TestCreateDocumentDeleteAfter(t *testing.T) {
	for _, route := range []struct{ name, method, path string }{
		{"paste", http.MethodPost, "/documents"},
		{"log", http.MethodPut, "/log"},
	} {
		t.Run(route.name, func(t *testing.T) {
			for _, tc := range []struct {
				name, ttl                          string
				enabled, supported, storageFailure bool
				status                             int
			}{
				{name: "permanent", ttl: "never", status: 200},
				{name: "absent", status: 200},
				{name: "temporary", ttl: "10m", enabled: true, supported: true, status: 200},
				{name: "maximum", ttl: "720h", enabled: true, supported: true, status: 200},
				{name: "disabled", ttl: "10m", status: 403},
				{name: "invalid", ttl: "tomorrow", enabled: true, supported: true, status: 400},
				{name: "negative", ttl: "-1h", enabled: true, supported: true, status: 400},
				{name: "zero", ttl: "0s", enabled: true, supported: true, status: 400},
				{name: "too long", ttl: "721h", enabled: true, supported: true, status: 400},
				{name: "unsupported", ttl: "10m", enabled: true, status: 500},
				{name: "storage error", ttl: "10m", enabled: true, supported: true, storageFailure: true, status: 500},
			} {
				t.Run(tc.name, func(t *testing.T) {
					h := setupHandler()
					h.DeleteAfterEnabled = tc.enabled
					store := &expiringStorage{mockStorage: mockStorage{data: map[string]string{}}}
					if tc.storageFailure {
						store.ttlErr = errors.New("write failed")
					}
					if tc.supported {
						h.Store = store
					}
					router := chi.NewRouter()
					h.RegisterRoutes(router)
					req := httptest.NewRequest(route.method, route.path, strings.NewReader("payload"))
					if tc.ttl != "" {
						req.Header.Set("X-Delete-After", tc.ttl)
					}
					rec := httptest.NewRecorder()
					before := time.Now()
					router.ServeHTTP(rec, req)
					require.Equal(t, tc.status, rec.Code)
					if tc.status != 200 {
						_, getErr := h.Store.Get("test123", false)
						require.Error(t, getErr)
						var body map[string]string
						require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
						require.NotEmpty(t, body["message"])
						return
					}
					if tc.supported {
						require.Equal(t, "payload", store.data["test123"])
						ttl, err := time.ParseDuration(tc.ttl)
						require.NoError(t, err)
						require.Equal(t, ttl, store.ttl)
						if route.path == "/documents" {
							var body struct {
								ExpiresAt time.Time `json:"expires_at"`
							}
							require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
							require.False(t, body.ExpiresAt.Before(before.Add(ttl)))
							require.False(t, body.ExpiresAt.After(time.Now().Add(ttl)))
						}
					} else if route.path == "/documents" {
						require.NotContains(t, rec.Body.String(), "expires_at")
					}
				})
			}
		})
	}
}

func TestDocumentReadWithExtensionAndHead(t *testing.T) {
	for _, route := range []string{"/documents/test123.yaml", "/raw/test123.yaml"} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			t.Run(method+route, func(t *testing.T) {
				h := setupHandler()
				require.NoError(t, h.Store.Set("test123", "hello <world>\n", false))
				router := chi.NewRouter()
				h.RegisterRoutes(router)
				rec := sendRequest(router, method, route, nil)
				require.Equal(t, 200, rec.Code)
				if method == http.MethodHead {
					require.Empty(t, rec.Body.String())
				} else if strings.HasPrefix(route, "/raw/") {
					require.Equal(t, "hello <world>\n", rec.Body.String())
				} else {
					var body map[string]string
					require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
					require.Equal(t, "hello <world>\n", body["data"])
				}
			})
		}
	}
}

func TestCreateDocumentMultipartAndBodyErrors(t *testing.T) {
	for _, route := range []string{"/documents", "/log"} {
		t.Run(route, func(t *testing.T) {
			h := setupHandler()
			router := chi.NewRouter()
			h.RegisterRoutes(router)
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			require.NoError(t, writer.WriteField("data", "multipart payload"))
			require.NoError(t, writer.Close())
			req := httptest.NewRequest(http.MethodPost, route, &body)
			req.Header.Set("Content-Type", writer.FormDataContentType())
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			require.Equal(t, 200, rec.Code)
			got, err := h.Store.Get("test123", false)
			require.NoError(t, err)
			require.Equal(t, "multipart payload", got)

			req = httptest.NewRequest(http.MethodPost, route, strings.NewReader("incomplete"))
			req.Header.Set("Content-Type", "multipart/form-data; boundary=missing")
			rec = httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			require.Equal(t, 500, rec.Code)

			req = httptest.NewRequest(http.MethodPost, route, nil)
			req.Body = io.NopCloser(errorReader{})
			rec = httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			require.Equal(t, 500, rec.Code)
		})
	}
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) { return 0, errors.New("broken stream") }

func TestDefaultRequestBodyLimit(t *testing.T) {
	h := setupHandler()
	h.MaxLength = 0
	router := chi.NewRouter()
	h.RegisterRoutes(router)
	rec := sendRequest(router, http.MethodPost, "/documents", strings.NewReader(strings.Repeat("x", (10<<20)+1)))
	require.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
	_, err := h.Store.Get("test123", false)
	require.Error(t, err, "an oversized body must not be stored")
}

func BenchmarkDocumentRoutes(b *testing.B) {
	originalLogger := log.Logger
	log.Logger = log.Logger.Level(zerolog.Disabled)
	b.Cleanup(func() { log.Logger = originalLogger })

	for _, size := range []int{1024, 64 << 10, 4 << 20} {
		for _, route := range []struct{ name, method, path string }{
			{"create", http.MethodPost, "/documents"},
			{"log", http.MethodPut, "/log"},
			{"json", http.MethodGet, "/documents/test123"},
			{"raw", http.MethodGet, "/raw/test123"},
		} {
			b.Run(fmt.Sprintf("%s/%d", route.name, size), func(b *testing.B) {
				h := setupHandler()
				h.MaxLength = size
				payload := strings.Repeat("x", size)
				if err := h.Store.Set("test123", payload, false); err != nil {
					b.Fatal(err)
				}
				router := chi.NewRouter()
				h.RegisterRoutes(router)
				b.ReportAllocs()
				b.SetBytes(int64(size))
				for b.Loop() {
					var body io.Reader
					if route.method != http.MethodGet {
						body = strings.NewReader(payload)
					}
					responseCode := sendRequest(router, route.method, route.path, body).Code
					if responseCode != http.StatusOK {
						b.Fatalf("status = %d", responseCode)
					}
				}
			})
		}
	}
}
