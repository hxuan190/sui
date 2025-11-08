package services

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog/log"
	// TODO: Add Redis client dependency with: go get github.com/redis/go-redis/v9
	// "github.com/redis/go-redis/v9"
)

// RedisCacheInterface defines the interface for Redis operations
// This allows for easy mocking in tests
type RedisCacheInterface interface {
	Get(ctx context.Context, key string) ([]byte, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	Del(ctx context.Context, keys ...string) error
	Exists(ctx context.Context, keys ...string) (int64, error)
	Close() error
}

// RedisCache provides a distributed L2 cache layer using Redis
type RedisCache struct {
	enabled    bool
	keyPrefix  string
	ttl        time.Duration
	compressor *Compressor

	// TODO: Uncomment when redis dependency is added
	// client     *redis.Client

	// Temporary mock store (remove when redis client is integrated)
	mockStore map[string][]byte

	// Metrics
	hitCount   atomic.Uint64
	missCount  atomic.Uint64
	setCount   atomic.Uint64
	errorCount atomic.Uint64
}

// RedisCacheConfig holds configuration for Redis cache
type RedisCacheConfig struct {
	Enabled          bool
	Address          string
	Password         string
	DB               int
	KeyPrefix        string
	TTL              time.Duration
	CompressionType  CompressionType
	CompressionLevel int
}

// DefaultRedisCacheConfig returns default configuration
func DefaultRedisCacheConfig() *RedisCacheConfig {
	return &RedisCacheConfig{
		Enabled:          false, // Disabled by default until Redis client is added
		Address:          "localhost:6379",
		Password:         "",
		DB:               0,
		KeyPrefix:        "", // No prefix - callers provide full keys
		TTL:              24 * time.Hour,
		CompressionType:  CompressionZstd,
		CompressionLevel: 3,
	}
}

// NewRedisCache creates a new Redis cache
func NewRedisCache(config *RedisCacheConfig) (*RedisCache, error) {
	if config == nil {
		config = DefaultRedisCacheConfig()
	}

	cache := &RedisCache{
		enabled:    config.Enabled,
		keyPrefix:  config.KeyPrefix,
		ttl:        config.TTL,
		compressor: NewCompressor(config.CompressionType, config.CompressionLevel),
		mockStore:  make(map[string][]byte),
	}

	if !config.Enabled {
		log.Info().Msg("RedisCache disabled")
		return cache, nil
	}

	// TODO: Uncomment when redis dependency is added
	/*
		cache.client = redis.NewClient(&redis.Options{
			Addr:     config.Address,
			Password: config.Password,
			DB:       config.DB,
			PoolSize: 10,
			MinIdleConns: 5,
		})

		// Test connection
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := cache.client.Ping(ctx).Err(); err != nil {
			return nil, fmt.Errorf("failed to connect to Redis: %w", err)
		}

		log.Info().
			Str("address", config.Address).
			Int("db", config.DB).
			Msg("RedisCache connected successfully")
	*/

	// Temporary: use in-memory mock
	log.Warn().Msg("RedisCache using in-memory mock - add Redis dependency to enable production mode")

	return cache, nil
}

// Get retrieves a value from the cache
func (c *RedisCache) Get(ctx context.Context, key string) ([]byte, error) {
	if !c.enabled {
		return nil, fmt.Errorf("redis cache is disabled")
	}

	fullKey := c.keyPrefix + key

	// TODO: Uncomment when redis client is integrated
	/*
		data, err := c.client.Get(ctx, fullKey).Bytes()
		if err == redis.Nil {
			c.missCount.Add(1)
			return nil, fmt.Errorf("key not found")
		}
		if err != nil {
			c.errorCount.Add(1)
			return nil, fmt.Errorf("redis get failed: %w", err)
		}

		c.hitCount.Add(1)

		// Decompress data
		decompressed, err := c.compressor.Decompress(data)
		if err != nil {
			c.errorCount.Add(1)
			return nil, fmt.Errorf("decompression failed: %w", err)
		}

		return decompressed, nil
	*/

	// Temporary mock implementation
	data, exists := c.mockStore[fullKey]
	if !exists {
		c.missCount.Add(1)
		return nil, fmt.Errorf("key not found")
	}

	c.hitCount.Add(1)

	// Decompress data
	decompressed, err := c.compressor.Decompress(data)
	if err != nil {
		c.errorCount.Add(1)
		return nil, fmt.Errorf("decompression failed: %w", err)
	}

	return decompressed, nil
}

// Set stores a value in the cache
func (c *RedisCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if !c.enabled {
		return nil // Silently skip if disabled
	}

	fullKey := c.keyPrefix + key

	// Compress data before storing
	compressed, err := c.compressor.Compress(value)
	if err != nil {
		c.errorCount.Add(1)
		return fmt.Errorf("compression failed: %w", err)
	}

	// TODO: Uncomment when redis client is integrated
	/*
		if err := c.client.Set(ctx, fullKey, compressed, ttl).Err(); err != nil {
			c.errorCount.Add(1)
			return fmt.Errorf("redis set failed: %w", err)
		}

		c.setCount.Add(1)

		log.Debug().
			Str("key", key).
			Int("original_size", len(value)).
			Int("compressed_size", len(compressed)).
			Float64("savings_pct", c.compressor.GetSavingsPercent(value, compressed)).
			Msg("Cached data in Redis")

		return nil
	*/

	// Temporary mock implementation
	c.mockStore[fullKey] = compressed
	c.setCount.Add(1)

	log.Debug().
		Str("key", key).
		Int("original_size", len(value)).
		Int("compressed_size", len(compressed)).
		Float64("savings_pct", c.compressor.GetSavingsPercent(value, compressed)).
		Msg("Cached data in mock Redis")

	return nil
}

// Del deletes keys from the cache
func (c *RedisCache) Del(ctx context.Context, keys ...string) error {
	if !c.enabled {
		return nil
	}

	for _, key := range keys {
		fullKey := c.keyPrefix + key
		delete(c.mockStore, fullKey)
	}

	return nil
}

// Exists checks if keys exist in the cache
func (c *RedisCache) Exists(ctx context.Context, keys ...string) (int64, error) {
	if !c.enabled {
		return 0, fmt.Errorf("redis cache is disabled")
	}

	count := int64(0)
	for _, key := range keys {
		fullKey := c.keyPrefix + key
		if _, exists := c.mockStore[fullKey]; exists {
			count++
		}
	}

	return count, nil
}

// Close closes the Redis connection
func (c *RedisCache) Close() error {
	if !c.enabled {
		return nil
	}

	// TODO: Uncomment when redis client is integrated
	/*
		if c.client != nil {
			return c.client.Close()
		}
	*/

	// Temporary: cleanup mock store
	c.mockStore = nil
	return nil
}

// GetStats returns cache statistics
func (c *RedisCache) GetStats() map[string]interface{} {
	hits := c.hitCount.Load()
	misses := c.missCount.Load()
	total := hits + misses

	hitRate := 0.0
	if total > 0 {
		hitRate = float64(hits) / float64(total)
	}

	return map[string]interface{}{
		"enabled":     c.enabled,
		"hit_count":   hits,
		"miss_count":  misses,
		"set_count":   c.setCount.Load(),
		"error_count": c.errorCount.Load(),
		"hit_rate":    hitRate,
		"total_keys":  len(c.mockStore),
	}
}

// GetHitRate returns the cache hit rate
func (c *RedisCache) GetHitRate() float64 {
	hits := c.hitCount.Load()
	misses := c.missCount.Load()
	total := hits + misses

	if total == 0 {
		return 0.0
	}

	return float64(hits) / float64(total)
}

// IsEnabled returns whether the cache is enabled
func (c *RedisCache) IsEnabled() bool {
	return c.enabled
}
