package storage

import (
	"strconv"
	"time"

	"github.com/bradfitz/gomemcache/memcache"
	"github.com/rs/zerolog/log"
)

const fixedExpirationFlag uint32 = 1

type MemcachedStorage struct {
	client     *memcache.Client
	expiration int
}

func (s *MemcachedStorage) SetWithDeleteAfter(key, value string, deleteAfter time.Duration) error {
	seconds := int32((deleteAfter + time.Second - 1) / time.Second)
	return s.client.Set(&memcache.Item{Key: key, Value: []byte(value), Expiration: seconds, Flags: fixedExpirationFlag})
}

func NewMemcachedStorage(host string, port int, expiration int) *MemcachedStorage {
	client := memcache.New(host + ":" + strconv.Itoa(port))

	// Check if connection is established
	if err := client.Ping(); err != nil {
		log.Error().Err(err).Msg("Failed to connect to Memcached")
	}

	return &MemcachedStorage{client: client, expiration: expiration}
}

var _ Storage = (*MemcachedStorage)(nil)

func (s *MemcachedStorage) Set(key string, value string, skip_expiration bool) error {
	item := &memcache.Item{
		Key:        key,
		Value:      []byte(value),
		Expiration: int32(s.expiration),
	}
	if skip_expiration {
		item.Expiration = 0
		item.Flags = fixedExpirationFlag
	}
	return s.client.Set(item)
}

func (s *MemcachedStorage) Get(key string, skip_expiration bool) (string, error) {
	item, err := s.client.Get(key)
	if err != nil {
		return "", err
	}

	if !skip_expiration && s.expiration > 0 && item.Flags&fixedExpirationFlag == 0 {
		if err := s.client.Touch(key, int32(s.expiration)); err != nil {
			return "", err
		}
	}

	return string(item.Value), nil
}

func (s *MemcachedStorage) Close() error {
	return s.client.Close()
}
