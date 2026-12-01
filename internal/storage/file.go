package storage

import (
	"bytes"
	"compress/gzip"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/armbian/ansi-hastebin/internal/unsafeconv"
	"github.com/klauspost/compress/zstd"
)

// Callers must finish writing a key before exposing it to readers and must not
// overwrite a key or reuse it while cleanup is deleting it.
type FileStorage struct {
	path        string
	compression string
}

var _ Storage = (*FileStorage)(nil)

// Encoders are borrowed exclusively; idle caches can be reclaimed by the GC.
// DecodeAll supports concurrent calls and does not retain returned payloads.
var fileZstdEncoders sync.Pool
var fileZstdDecoder = sync.OnceValues(func() (*zstd.Decoder, error) { return zstd.NewReader(nil) })

func md5Hex(input string) string {
	sum := md5.Sum([]byte(input))

	return hex.EncodeToString(sum[:])
}

func NewFileStorage(path, compression string, _ time.Duration) Storage {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		os.Mkdir(path, 0700)
	}

	return &FileStorage{path: path, compression: compression}
}

func (fs *FileStorage) Set(key string, value string, skip_expiration bool) error {
	return fs.set(key, value, 0)
}

func (fs *FileStorage) SetWithDeleteAfter(key, value string, deleteAfter time.Duration) error {
	return fs.set(key, value, deleteAfter)
}

func (fs *FileStorage) set(key string, value string, deleteAfter time.Duration) error {
	dst := filepath.Join(fs.path, md5Hex(key))

	var output []byte
	var suffix string

	switch fs.compression {
	case "zstd":
		suffix = ".zst"

		encoder, _ := fileZstdEncoders.Get().(*zstd.Encoder)
		if encoder == nil {
			var err error
			encoder, err = zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithZeroFrames(true))
			if err != nil {
				return err
			}
		}

		output = encoder.EncodeAll(unsafeconv.UnsafeBytes(value), nil)
		fileZstdEncoders.Put(encoder)

	case "gzip":
		suffix = ".gz"

		var buf bytes.Buffer
		w := gzip.NewWriter(&buf)
		_, writeErr := w.Write(unsafeconv.UnsafeBytes(value))
		if err := errors.Join(writeErr, w.Close()); err != nil {
			return err
		}

		output = buf.Bytes()

	default:
		suffix = ""
		output = unsafeconv.UnsafeBytes(value)
	}

	dst += suffix

	if err := os.WriteFile(dst, output, 0600); err != nil {
		return err
	}

	baseDst := filepath.Join(fs.path, md5Hex(key))
	for _, alternative := range []string{"", ".gz", ".zst"} {
		if baseDst+alternative != dst {
			if err := os.Remove(baseDst + alternative); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}

	metadataPath := baseDst + ".expires"
	if deleteAfter <= 0 {
		if err := os.Remove(metadataPath); err != nil && !os.IsNotExist(err) {
			return err
		}

		return nil
	}

	return os.WriteFile(metadataPath, []byte(strconv.FormatInt(time.Now().Add(deleteAfter).Unix(), 10)), 0600)
}

func expiredFile(path string) (bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read expiry: %w", err)
	}

	deadline, err := strconv.ParseInt(string(data), 10, 64)
	if err != nil {
		return false, fmt.Errorf("parse expiry %s: %w", path, err)
	}

	return time.Now().Unix() >= deadline, nil
}

func (fs *FileStorage) Get(key string, _ bool) (string, error) {
	base := filepath.Join(fs.path, md5Hex(key))

	expired, err := expiredFile(base + ".expires")
	if err != nil {
		return "", err
	}
	if expired {
		return "", os.ErrNotExist
	}

	// Preserve the legacy lookup order while surfacing I/O and decoding failures.
	for _, suffix := range []string{"", ".zst", ".gz"} {
		data, err := os.ReadFile(base + suffix)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("read paste: %w", err)
		}

		switch suffix {
		case ".zst":
			decoder, err := fileZstdDecoder()
			if err != nil {
				return "", fmt.Errorf("open zstd paste: %w", err)
			}

			data, err = decoder.DecodeAll(data, nil)
			if err != nil {
				return "", fmt.Errorf("decode zstd paste: %w", err)
			}

		case ".gz":
			reader, err := gzip.NewReader(bytes.NewReader(data))
			if err != nil {
				return "", fmt.Errorf("open gzip paste: %w", err)
			}
			defer reader.Close()

			data, err = io.ReadAll(reader)
			if err != nil {
				return "", fmt.Errorf("decode gzip paste: %w", err)
			}
		}

		return unsafeconv.UnsafeString(data), nil
	}

	return "", os.ErrNotExist
}

func (fs *FileStorage) Close() error {
	return nil
}

func (fs *FileStorage) CleanupExpired() (int, error) {
	dir, err := os.Open(fs.path)
	if err != nil {
		return 0, err
	}

	defer dir.Close()

	removed := 0
	var cleanupErr error

	for {
		names, readErr := dir.Readdirnames(512)
		for _, name := range names {
			if !strings.HasSuffix(name, ".expires") {
				continue
			}

			expired, err := expiredFile(filepath.Join(fs.path, name))
			if err != nil {
				cleanupErr = errors.Join(cleanupErr, err)
				continue
			}
			if !expired {
				continue
			}

			base := filepath.Join(fs.path, strings.TrimSuffix(name, ".expires"))
			if err := removeExpiredPaste(base); err != nil {
				cleanupErr = errors.Join(cleanupErr, err)
				continue
			}

			removed++
		}

		if readErr == io.EOF {
			return removed, cleanupErr
		}
		if readErr != nil {
			return removed, errors.Join(cleanupErr, readErr)
		}
	}
}

func removeExpiredPaste(base string) error {
	// Keep the expiry marker if any payload cannot be deleted.
	for _, suffix := range []string{"", ".gz", ".zst", ".expires"} {
		if err := os.Remove(base + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}

	return nil
}
