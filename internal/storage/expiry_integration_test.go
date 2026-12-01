//go:build integration

package storage

import (
	"errors"
	"testing"
	"time"

	"github.com/bradfitz/gomemcache/memcache"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestStorageFixedLifetime(t *testing.T) {
	for _, tc := range []struct {
		name    string
		open    func(*testing.T) Storage
		missing func(string, error) bool
	}{
		{"redis", func(t *testing.T) Storage {
			host, port, cleanup := setupRedisContainer(t)
			t.Cleanup(cleanup)
			return NewRedisStorage(host, port, "", "", time.Hour)
		}, func(_ string, err error) bool { return errors.Is(err, redis.Nil) }},
		{"memcached", func(t *testing.T) Storage {
			host, port, cleanup := setupMemcachedContainer(t)
			t.Cleanup(cleanup)
			return NewMemcachedStorage(host, port, 3600)
		}, func(_ string, err error) bool { return errors.Is(err, memcache.ErrCacheMiss) }},
		{"mongodb", func(t *testing.T) Storage {
			host, port, cleanup := setupMongoContainer(t)
			t.Cleanup(cleanup)
			return NewMongoDBStorage(host, port, "", "", "testdb", time.Hour)
		}, func(_ string, err error) bool {
			return errors.Is(err, ErrNotFound) || errors.Is(err, mongo.ErrNoDocuments)
		}},
		{"postgres", func(t *testing.T) Storage {
			host, port, cleanup := setupTestContainer(t)
			t.Cleanup(cleanup)
			return NewPostgresStorage(host, port, "test", "test", "testdb", 3600)
		}, func(value string, err error) bool { return err == nil && value == "" }},
		{"s3", func(t *testing.T) Storage {
			host, port, cleanup := setupMinio(t)
			t.Cleanup(cleanup)
			return NewS3Storage(host, port, minioUser, minioPass, minioRegion, minioBucket)
		}, func(_ string, err error) bool { return errors.Is(err, ErrNotFound) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := tc.open(t)
			t.Cleanup(func() { require.NoError(t, store.Close()) })
			expiring, ok := store.(DeleteAfterStorage)
			require.True(t, ok)
			require.NoError(t, expiring.SetWithDeleteAfter("fixed", "content", 3*time.Second))
			value, err := store.Get("fixed", false)
			require.NoError(t, err)
			require.Equal(t, "content", value)
			// Repeated reads must not replace the fixed lifetime with the one-hour sliding TTL.
			require.Eventually(t, func() bool { value, err := store.Get("fixed", false); return tc.missing(value, err) }, 8*time.Second, 100*time.Millisecond)
			require.NoError(t, store.Set("fixed", "replacement", false))
			value, err = store.Get("fixed", false)
			require.NoError(t, err)
			require.Equal(t, "replacement", value)
		})
	}
}
