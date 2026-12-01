package storage

import (
	"context"
	"strconv"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/redis/go-redis/v9"
)

type RedisStorage struct {
	client     *redis.Client
	expiration time.Duration
}

func NewRedisStorage(host string, port int, username string, password string, expiration time.Duration) *RedisStorage {
	client := redis.NewClient(&redis.Options{
		Addr:     host + ":" + strconv.Itoa(port),
		Username: username,
		Password: password,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Check if connection is established with 5s timeout
	if status := client.Ping(ctx); status.Err() != nil {
		log.Fatal().Err(status.Err()).Msg("Failed to connect to Redis")
	}

	return &RedisStorage{client: client, expiration: expiration}
}

var _ Storage = (*RedisStorage)(nil)

// The marker has the same lifetime as its value and disappears with it.
func redisExpiryMarker(key string) string { return key + ":fixed-expiration" }

func (s *RedisStorage) Set(key, value string, skipExpiration bool) error {
	expiry := s.expiration
	if skipExpiration {
		expiry = 0
	}
	return s.set(key, value, expiry, skipExpiration)
}

func (s *RedisStorage) SetWithDeleteAfter(key, value string, deleteAfter time.Duration) error {
	return s.set(key, value, deleteAfter, true)
}

func (s *RedisStorage) set(key, value string, expiry time.Duration, fixed bool) error {
	ctx := context.Background()
	_, err := s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Set(ctx, key, value, expiry)
		if fixed {
			pipe.Set(ctx, redisExpiryMarker(key), "1", expiry)
		} else {
			pipe.Del(ctx, redisExpiryMarker(key))
		}
		return nil
	})
	return err
}

// Read and refresh atomically, without touching fixed or explicitly permanent pastes.
var redisRead = redis.NewScript(`
local value = redis.call('GET', KEYS[1])
if value and redis.call('EXISTS', KEYS[2]) == 0 then
    redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return value
`)

func (s *RedisStorage) Get(key string, skipExpiration bool) (string, error) {
	ctx := context.Background()
	if skipExpiration || s.expiration <= 0 {
		return s.client.Get(ctx, key).Result()
	}
	return redisRead.Run(ctx, s.client, []string{key, redisExpiryMarker(key)}, max(1, s.expiration.Milliseconds())).Text()
}

func (s *RedisStorage) Close() error {
	return s.client.Close()
}
