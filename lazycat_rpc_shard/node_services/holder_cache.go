package node_services

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/hxuan190/guppy_rpc/services"
	"github.com/rs/zerolog/log"
)

type HolderCacheService struct {
	l1Cache   *LRUCache
	l2Cache   *services.RedisCache
	indexSvc  *HolderIndexService
	l1Enabled bool
	l2Enabled bool

	l1HitCount  atomic.Uint64
	l1MissCount atomic.Uint64
	l2HitCount  atomic.Uint64
	l2MissCount atomic.Uint64
	dbHitCount  atomic.Uint64
	totalCount  atomic.Uint64
}

type HolderCacheConfig struct {
	L1Enabled   bool
	L1MaxSize   int
	L2Enabled   bool
	L2KeyPrefix string
	L2TTL       time.Duration
	L2Address   string
	L2Password  string
	L2DB        int
}

func DefaultHolderCacheConfig() *HolderCacheConfig {
	return &HolderCacheConfig{
		L1Enabled:   true,
		L1MaxSize:   10000,
		L2Enabled:   false,
		L2KeyPrefix: "sui:holder:",
		L2TTL:       1 * time.Hour,
		L2Address:   "localhost:6379",
		L2Password:  "",
		L2DB:        0,
	}
}

func NewHolderCacheService(config *HolderCacheConfig, indexSvc *HolderIndexService) (*HolderCacheService, error) {
	if config == nil {
		config = DefaultHolderCacheConfig()
	}

	svc := &HolderCacheService{
		indexSvc:  indexSvc,
		l1Enabled: config.L1Enabled,
		l2Enabled: config.L2Enabled,
	}

	if config.L1Enabled {
		svc.l1Cache = NewLRUCache(config.L1MaxSize)
		log.Info().Int("max_size", config.L1MaxSize).Msg("Holder L1 cache enabled")
	}

	if config.L2Enabled {
		redisConfig := &services.RedisCacheConfig{
			Enabled:          true,
			Address:          config.L2Address,
			Password:         config.L2Password,
			DB:               config.L2DB,
			KeyPrefix:        config.L2KeyPrefix,
			TTL:              config.L2TTL,
			CompressionType:  services.CompressionZstd,
			CompressionLevel: 3,
		}

		redisCache, err := services.NewRedisCache(redisConfig)
		if err != nil {
			return nil, fmt.Errorf("failed to create Redis cache: %w", err)
		}

		svc.l2Cache = redisCache
		log.Info().
			Str("address", config.L2Address).
			Str("prefix", config.L2KeyPrefix).
			Dur("ttl", config.L2TTL).
			Msg("Holder L2 cache enabled")
	}

	return svc, nil
}

func (s *HolderCacheService) GetHolderBalance(ctx context.Context, owner, coinType string) (*HolderBalance, error) {
	s.totalCount.Add(1)
	cacheKey := s.buildCacheKey(owner, coinType)

	if s.l1Enabled && s.l1Cache != nil {
		if cached, ok := s.l1Cache.Get(cacheKey); ok {
			s.l1HitCount.Add(1)
			var balance HolderBalance
			if err := json.Unmarshal(cached, &balance); err == nil {
				log.Debug().
					Str("owner", owner).
					Str("coin_type", coinType).
					Msg("Holder balance found in L1 cache")
				return &balance, nil
			}
		}
		s.l1MissCount.Add(1)
	}

	if s.l2Enabled && s.l2Cache != nil && s.l2Cache.IsEnabled() {
		data, err := s.l2Cache.Get(ctx, cacheKey)
		if err == nil && data != nil {
			var balance HolderBalance
			if err := json.Unmarshal(data, &balance); err == nil {
				s.l2HitCount.Add(1)

				if s.l1Enabled && s.l1Cache != nil {
					s.l1Cache.Set(cacheKey, data)
				}

				log.Debug().
					Str("owner", owner).
					Str("coin_type", coinType).
					Msg("Holder balance found in L2 cache")
				return &balance, nil
			}
		}
		s.l2MissCount.Add(1)
	}

	balance, err := s.indexSvc.GetHolderBalance(ctx, owner, coinType)
	if err != nil {
		return nil, err
	}

	s.dbHitCount.Add(1)

	s.cacheHolderBalance(ctx, cacheKey, balance)

	log.Debug().
		Str("owner", owner).
		Str("coin_type", coinType).
		Msg("Holder balance found in database")

	return balance, nil
}

func (s *HolderCacheService) UpdateHolderBalance(ctx context.Context, owner, coinType string, balance uint64, numCoins uint32) error {
	err := s.indexSvc.UpdateHolderBalance(ctx, owner, coinType, balance, numCoins)
	if err != nil {
		return err
	}

	cacheKey := s.buildCacheKey(owner, coinType)
	s.invalidateCache(ctx, cacheKey)

	return nil
}

func (s *HolderCacheService) cacheHolderBalance(ctx context.Context, key string, balance *HolderBalance) {
	data, err := json.Marshal(balance)
	if err != nil {
		return
	}

	if s.l1Enabled && s.l1Cache != nil {
		s.l1Cache.Set(key, data)
	}

	if s.l2Enabled && s.l2Cache != nil && s.l2Cache.IsEnabled() {
		if err := s.l2Cache.Set(ctx, key, data, 1*time.Hour); err != nil {
			log.Debug().Err(err).Str("key", key).Msg("Failed to cache holder balance in Redis")
		}
	}
}

func (s *HolderCacheService) invalidateCache(ctx context.Context, key string) {
	if s.l1Enabled && s.l1Cache != nil {
		s.l1Cache.Delete(key)
	}

	if s.l2Enabled && s.l2Cache != nil && s.l2Cache.IsEnabled() {
		s.l2Cache.Del(ctx, key)
	}
}

func (s *HolderCacheService) buildCacheKey(owner, coinType string) string {
	return fmt.Sprintf("%s:%s", owner, coinType)
}

func (s *HolderCacheService) GetStats() map[string]interface{} {
	total := s.totalCount.Load()
	l1Hits := s.l1HitCount.Load()
	l1Misses := s.l1MissCount.Load()
	l2Hits := s.l2HitCount.Load()
	l2Misses := s.l2MissCount.Load()
	dbHits := s.dbHitCount.Load()

	l1HitRate := 0.0
	if total > 0 {
		l1HitRate = float64(l1Hits) / float64(total)
	}

	l2HitRate := 0.0
	if l1Misses > 0 {
		l2HitRate = float64(l2Hits) / float64(l1Misses)
	}

	totalHitRate := 0.0
	if total > 0 {
		totalHitRate = float64(l1Hits+l2Hits) / float64(total)
	}

	stats := map[string]interface{}{
		"total_requests": total,
		"l1_enabled":     s.l1Enabled,
		"l1_hit_count":   l1Hits,
		"l1_miss_count":  l1Misses,
		"l1_hit_rate":    l1HitRate,
		"l2_enabled":     s.l2Enabled,
		"l2_hit_count":   l2Hits,
		"l2_miss_count":  l2Misses,
		"l2_hit_rate":    l2HitRate,
		"db_hit_count":   dbHits,
		"total_hit_rate": totalHitRate,
	}

	if s.l1Enabled && s.l1Cache != nil {
		l1Stats := s.l1Cache.GetStats()
		stats["l1_size"] = l1Stats.Items
		stats["l1_max_size"] = l1Stats.Capacity
	}

	if s.l2Enabled && s.l2Cache != nil {
		l2Stats := s.l2Cache.GetStats()
		stats["l2_stats"] = l2Stats
	}

	return stats
}

func (s *HolderCacheService) Close() error {
	if s.l2Cache != nil {
		return s.l2Cache.Close()
	}
	return nil
}
