package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/armbian/ansi-hastebin/internal/keygenerator"
	"github.com/armbian/ansi-hastebin/internal/storage"
	"github.com/armbian/ansi-hastebin/internal/unsafeconv"
	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/rs/zerolog/log"
)

var (
	requestBodyBufferPool = sync.Pool{
		New: func() any { return new([32 << 10]byte) },
	}

	pasteCreated = promauto.NewCounter(prometheus.CounterOpts{
		Name: "hastebin_paste_created",
		Help: "The total number of pastes created",
	})

	pasteRead = promauto.NewCounter(prometheus.CounterOpts{
		Name: "hastebin_paste_read",
		Help: "The total number of pastes read",
	})
)

// DocumentHandler manages document operations
type DocumentHandler struct {
	KeyLength          int
	MaxLength          int
	Store              storage.Storage
	KeyGenerator       keygenerator.KeyGenerator
	DeleteAfterEnabled bool
}

func NewDocumentHandler(keyLength, maxLength int, store storage.Storage, keyGenerator keygenerator.KeyGenerator) *DocumentHandler {
	return &DocumentHandler{
		KeyLength:    keyLength,
		MaxLength:    maxLength,
		Store:        store,
		KeyGenerator: keyGenerator,
	}
}

// RegisterRoutes registers document routes
func (h *DocumentHandler) RegisterRoutes(r chi.Router) {
	r.Get("/raw/{id}", h.HandleRawGet)
	r.Head("/raw/{id}", h.HandleRawGet)

	r.Post("/log", h.HandlePutLog)
	r.Put("/log", h.HandlePutLog)

	r.Post("/documents", h.HandlePost)

	r.Get("/documents/{id}", h.HandleGet)
	r.Head("/documents/{id}", h.HandleGet)
}

// Handle retrieving a document
func (h *DocumentHandler) HandleGet(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	key, _, _ := strings.Cut(id, ".")

	data, err := h.Store.Get(key, false)

	if data != "" && err == nil {
		log.Info().Str("key", key).Msg("Retrieved document")
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}

		pasteRead.Inc()
		json.NewEncoder(w).Encode(struct {
			Data string `json:"data"`
			Key  string `json:"key"`
		}{
			Data: data,
			Key:  key,
		})
	} else {
		log.Info().Str("key", key).Msg("Document not found")
		http.Error(w, `{"message": "Document not found."}`, http.StatusNotFound)
	}
}

// Handle retrieving raw document
func (h *DocumentHandler) HandleRawGet(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	key, _, _ := strings.Cut(id, ".")

	data, err := h.Store.Get(key, false)

	if data != "" && err == nil {
		log.Info().Str("key", key).Msg("Retrieved raw document")
		w.Header().Set("Content-Type", "text/plain; charset=UTF-8")
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}

		pasteRead.Inc()
		w.Write(unsafeconv.UnsafeBytes(data))
	} else {
		log.Info().Str("key", key).Msg("Raw document not found")
		http.Error(w, `{"message": "Document not found."}`, http.StatusNotFound)
	}
}

// HandlePost stores a paste and returns its key and optional deadline.
func (h *DocumentHandler) HandlePost(w http.ResponseWriter, r *http.Request) {
	key, expiresAt, ok := h.createDocument(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		Key       string     `json:"key"`
		ExpiresAt *time.Time `json:"expires_at,omitempty"`
	}{Key: key, ExpiresAt: expiresAt})
}

// HandlePutLog stores a paste and returns a direct link.
func (h *DocumentHandler) HandlePutLog(w http.ResponseWriter, r *http.Request) {
	key, _, ok := h.createDocument(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	fmt.Fprintf(w, "\nhttps://%s/%s\n\n", r.Host, key)
}

func (h *DocumentHandler) createDocument(w http.ResponseWriter, r *http.Request) (string, *time.Time, bool) {
	var body strings.Builder
	if err := h.readBody(w, r, &body); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			http.Error(w, `{"message": "Document exceeds maximum length."}`, http.StatusRequestEntityTooLarge)
		} else {
			log.Error().Err(err).Msg("Failed to read request body")
			http.Error(w, `{"message": "Error reading request body."}`, http.StatusInternalServerError)
		}
		return "", nil, false
	}
	key := h.KeyGenerator.Generate(h.KeyLength)
	expiresAt, err := h.storeDocument(key, body.String(), r.Header.Get("X-Delete-After"))
	if err != nil {
		switch {
		case errors.Is(err, errInvalidDeleteAfter):
			http.Error(w, `{"message": "Invalid delete-after value."}`, http.StatusBadRequest)
		case errors.Is(err, errDeleteAfterDisabled):
			http.Error(w, `{"message": "Delete-after is disabled."}`, http.StatusForbidden)
		default:
			log.Error().Err(err).Str("key", key).Msg("Failed to store document")
			http.Error(w, `{"message": "Error storing document."}`, http.StatusInternalServerError)
		}
		return "", nil, false
	}
	pasteCreated.Inc()
	log.Info().Str("key", key).Msg("Added document")
	return key, expiresAt, true
}

var errInvalidDeleteAfter = errors.New("invalid delete-after")
var errDeleteAfterDisabled = errors.New("delete-after is disabled")

func (h *DocumentHandler) storeDocument(key, value, deleteAfter string) (*time.Time, error) {
	if deleteAfter == "" || deleteAfter == "never" {
		return nil, h.Store.Set(key, value, false)
	}
	if !h.DeleteAfterEnabled {
		return nil, errDeleteAfterDisabled
	}
	ttl, err := time.ParseDuration(deleteAfter)
	if err != nil || ttl <= 0 || ttl > 30*24*time.Hour {
		return nil, errInvalidDeleteAfter
	}
	store, ok := h.Store.(storage.DeleteAfterStorage)
	if !ok {
		return nil, errors.New("storage backend does not support delete-after")
	}
	if err := store.SetWithDeleteAfter(key, value, ttl); err != nil {
		return nil, err
	}
	expiresAt := time.Now().Add(ttl).UTC()
	return &expiresAt, nil
}

// Reads body from the request
func (h *DocumentHandler) readBody(w http.ResponseWriter, r *http.Request, buffer *strings.Builder) error {
	limit := int64(h.MaxLength)
	if limit <= 0 {
		limit = 10 << 20 // Default 10MB limit if not specified to avoid reading infinite body.
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)

	if strings.Contains(r.Header.Get("Content-Type"), "multipart/form-data") {
		err := r.ParseMultipartForm(1 << 20)
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		if err != nil {
			return err
		}
		if val, ok := r.Form["data"]; ok && len(val) > 0 {
			buffer.WriteString(val[0])
		}
	} else {
		copyBuffer := requestBodyBufferPool.Get().(*[32 << 10]byte)
		defer requestBodyBufferPool.Put(copyBuffer)
		_, err := io.CopyBuffer(buffer, r.Body, copyBuffer[:])
		if err != nil {
			return err
		}
	}
	return nil
}
