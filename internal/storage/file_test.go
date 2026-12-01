package storage

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/require"
)

func setupTempDir(t *testing.T) (string, func()) {
	dir, err := os.MkdirTemp("", "filestorage_test")
	require.NoError(t, err)
	cleanup := func() { os.RemoveAll(dir) }
	return dir, cleanup
}

func TestFileStorage(t *testing.T) {
	dir, cleanup := setupTempDir(t)
	t.Cleanup(cleanup)

	const expiration = 2 // seconds
	store := NewFileStorage(dir, "none", expiration)

	// Test Set
	err := store.Set("testKey", "testValue", false)
	require.NoError(t, err)

	// Test Get
	val, err := store.Get("testKey", false)
	require.NoError(t, err)
	require.Equal(t, "testValue", val)

	_, err = store.Get("testKey", false)
	require.NoError(t, err)

	_, err = store.Get("testKey2", false)
	require.True(t, os.IsNotExist(err))

	require.NoError(t, store.Close())
}

func TestFileStorageSkipExpiration(t *testing.T) {
	dir, cleanup := setupTempDir(t)
	t.Cleanup(cleanup)

	const expiration = 2 // seconds
	store := NewFileStorage(dir, "none", expiration)

	// Test Set
	err := store.Set("persistentKey", "persistentValue", true)
	require.NoError(t, err)

	// Test Get with skip_expiration
	val, err := store.Get("persistentKey", true)
	require.NoError(t, err)
	require.Equal(t, "persistentValue", val)

	require.NoError(t, store.Close())
}

func TestFileStorageCompression(t *testing.T) {
	dir, cleanup := setupTempDir(t)
	t.Cleanup(cleanup)

	// Test zstd
	storeZstd := NewFileStorage(dir, "zstd", 2)
	err := storeZstd.Set("zstdKey", "zstdValue", false)
	require.NoError(t, err)

	val, err := storeZstd.Get("zstdKey", false)
	require.NoError(t, err)
	require.Equal(t, "zstdValue", val)

	// Test gzip
	storeGzip := NewFileStorage(dir, "gzip", 2)
	err = storeGzip.Set("gzipKey", "gzipValue", false)
	require.NoError(t, err)

	val, err = storeGzip.Get("gzipKey", false)
	require.NoError(t, err)
	require.Equal(t, "gzipValue", val)
}

func TestFileStorageFixedExpiryOnRead(t *testing.T) {
	for _, compression := range []string{"none", "gzip", "zstd"} {
		t.Run(compression, func(t *testing.T) {
			store := NewFileStorage(t.TempDir(), compression, 0).(*FileStorage)
			require.NoError(t, store.SetWithDeleteAfter("key", "private content", time.Hour))
			metadata := filepath.Join(store.path, md5Hex("key")+".expires")
			original, err := os.ReadFile(metadata)
			require.NoError(t, err)
			for range 2 {
				value, err := store.Get("key", false)
				require.NoError(t, err)
				require.Equal(t, "private content", value)
			}
			after, err := os.ReadFile(metadata)
			require.NoError(t, err)
			require.Equal(t, original, after, "reading must not extend the fixed deadline")
			require.NoError(t, os.WriteFile(metadata, []byte(strconv.FormatInt(time.Now().Add(-time.Minute).Unix(), 10)), 0600))
			for _, skip := range []bool{false, true} {
				value, err := store.Get("key", skip)
				require.ErrorIs(t, err, os.ErrNotExist)
				require.Empty(t, value, "expired data must be hidden before background cleanup")
			}
			require.NoError(t, store.Set("key", "permanent replacement", false))
			_, err = os.Stat(metadata)
			require.ErrorIs(t, err, os.ErrNotExist)
			value, err := store.Get("key", false)
			require.NoError(t, err)
			require.Equal(t, "permanent replacement", value)
		})
	}
}

func TestFileStorageReadFailures(t *testing.T) {
	for _, tc := range []struct {
		name, suffix string
		directory    bool
	}{
		{name: "corrupt gzip", suffix: ".gz"}, {name: "corrupt zstd", suffix: ".zst"}, {name: "data is a directory", directory: true}, {name: "invalid expiry", suffix: ".expires"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			store := NewFileStorage(dir, "none", 0)
			path := filepath.Join(dir, md5Hex("key")+tc.suffix)
			if tc.directory {
				require.NoError(t, os.Mkdir(path, 0700))
			} else {
				require.NoError(t, os.WriteFile(path, []byte("invalid data"), 0600))
			}
			_, err := store.Get("key", false)
			require.Error(t, err)
			require.NotErrorIs(t, err, os.ErrNotExist, "storage corruption must not be disguised as a missing paste")
		})
	}
}

func TestFileStorageSetReturnsWriteError(t *testing.T) {
	dir := t.TempDir()
	store := NewFileStorage(dir, "none", 0)
	require.NoError(t, os.Mkdir(filepath.Join(dir, md5Hex("key")), 0700))
	require.Error(t, store.Set("key", "data", false))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, md5Hex("key"), entries[0].Name())
}

func TestFileStorageCleanupContinuesAfterBadMetadata(t *testing.T) {
	dir := t.TempDir()
	store := NewFileStorage(dir, "none", 0).(*FileStorage)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "bad.expires"), []byte("invalid"), 0600))
	require.NoError(t, store.SetWithDeleteAfter("expired", "data", time.Hour))
	require.NoError(t, os.WriteFile(filepath.Join(dir, md5Hex("expired")+".expires"), []byte("1"), 0600))
	require.NoError(t, store.Set("permanent", "keep", false))
	removed, err := store.CleanupExpired()
	require.Error(t, err)
	require.Equal(t, 1, removed)
	value, err := store.Get("permanent", false)
	require.NoError(t, err)
	require.Equal(t, "keep", value)
	_, err = os.Stat(filepath.Join(dir, "bad.expires"))
	require.NoError(t, err)
}

func TestFileStorageConcurrentAccess(t *testing.T) {
	store := NewFileStorage(t.TempDir(), "none", 0).(*FileStorage)
	require.NoError(t, store.SetWithDeleteAfter("expired", "old content", time.Hour))
	require.NoError(t, os.WriteFile(filepath.Join(store.path, md5Hex("expired")+".expires"), []byte("1"), 0600))
	published := make(chan string, 30)
	errs := make(chan error, 3)
	var workers sync.WaitGroup
	var removedTotal int
	workers.Go(func() {
		defer close(published)
		for i := range 30 {
			key := fmt.Sprint(i)
			if err := store.Set(key, "content-"+key, false); err != nil {
				errs <- err
				return
			}
			// Like the API, expose a key only after writing completes.
			published <- key
		}
	})
	workers.Go(func() {
		for key := range published {
			value, err := store.Get(key, false)
			if err != nil {
				errs <- err
				return
			}
			if value != "content-"+key {
				errs <- fmt.Errorf("inconsistent content for %s", key)
				return
			}
		}
	})
	workers.Go(func() {
		for range 30 {
			removed, err := store.CleanupExpired()
			if err != nil {
				errs <- err
				return
			}
			removedTotal += removed
		}
	})
	workers.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	require.Equal(t, 1, removedTotal)
}

func TestFileStorageCleanupKeepsExpiryWhenPayloadCannotBeRemoved(t *testing.T) {
	dir := t.TempDir()
	store := NewFileStorage(dir, "none", 0).(*FileStorage)
	base := filepath.Join(dir, md5Hex("expired"))
	require.NoError(t, os.Mkdir(base, 0700))
	require.NoError(t, os.WriteFile(filepath.Join(base, "blocked"), []byte("data"), 0600))
	require.NoError(t, os.WriteFile(base+".expires", []byte("1"), 0600))
	removed, err := store.CleanupExpired()
	require.Error(t, err)
	require.Zero(t, removed)
	_, err = os.Stat(base + ".expires")
	require.NoError(t, err, "failed deletion must not make expired data appear permanent")
	value, err := store.Get("expired", false)
	require.ErrorIs(t, err, os.ErrNotExist)
	require.Empty(t, value)
}

func BenchmarkFileStorageCleanup(b *testing.B) {
	for _, count := range []int{0, 512, 2048} {
		b.Run(fmt.Sprintf("live/%d", count), func(b *testing.B) {
			store := NewFileStorage(b.TempDir(), "none", 0).(*FileStorage)
			for i := range count {
				if err := store.SetWithDeleteAfter(fmt.Sprint(i), "content", time.Hour); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportAllocs()
			for b.Loop() {
				removed, err := store.CleanupExpired()
				if err != nil {
					b.Fatal(err)
				}
				if removed != 0 {
					b.Fatal("removed an unexpired paste")
				}
			}
		})
	}
}

func TestFileStorageZstdCodecReuse(t *testing.T) {
	for _, name := range []string{"one", "two", "three", "four"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := NewFileStorage(t.TempDir(), "zstd", 0)
			payload := strings.Repeat(name+"\n", 20000)
			require.NoError(t, store.Set("first", payload, false))
			first, err := store.Get("first", false)
			require.NoError(t, err)
			for range 5 {
				require.NoError(t, store.Set("second", "another payload", false))
				second, err := store.Get("second", false)
				require.NoError(t, err)
				require.Equal(t, "another payload", second)
				require.Equal(t, payload, first, "later decodes must not mutate earlier results")
			}
		})
	}
}

func TestFileStorageZstdCompatibility(t *testing.T) {
	for _, tc := range []struct{ name, payload string }{
		{"empty", ""}, {"unicode and binary", strings.Repeat("merhaba 🌍\x00\xff\n", 10000)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			store := NewFileStorage(dir, "zstd", 0)
			var legacy bytes.Buffer
			writer, err := zstd.NewWriter(&legacy)
			require.NoError(t, err)
			_, err = io.WriteString(writer, tc.payload)
			require.NoError(t, err)
			require.NoError(t, writer.Close())
			require.NoError(t, os.WriteFile(filepath.Join(dir, md5Hex("legacy")+".zst"), legacy.Bytes(), 0600))
			value, err := store.Get("legacy", false)
			require.NoError(t, err)
			require.Equal(t, tc.payload, value)

			require.NoError(t, store.Set("current", tc.payload, false))
			encoded, err := os.ReadFile(filepath.Join(dir, md5Hex("current")+".zst"))
			require.NoError(t, err)
			require.NotEmpty(t, encoded, "even an empty paste should be a valid Zstd frame")
			reader, err := zstd.NewReader(bytes.NewReader(encoded))
			require.NoError(t, err)
			defer reader.Close()
			decoded, err := io.ReadAll(reader)
			require.NoError(t, err)
			require.Equal(t, tc.payload, string(decoded))
		})
	}
}
