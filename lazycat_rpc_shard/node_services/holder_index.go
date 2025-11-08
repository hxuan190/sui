package node_services

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/cockroachdb/pebble"
	"github.com/hxuan190/guppy_rpc/services"
)

const (
	HolderBalancePrefix = "holder:"
	TopHoldersPrefix    = "top:"
	CoinStatsPrefix     = "stats:coin:"
)

var (
	ErrInvalidCoinType = errors.New("invalid coin type")
)

type HolderBalance struct {
	Owner        string
	CoinType     string
	TotalBalance uint64
	NumCoins     uint32
	LastUpdated  uint64
}

type CoinTypeStats struct {
	CoinType      string
	UniqueHolders uint64
	TotalSupply   uint64
	LastUpdated   uint64
}

type HolderIndexService struct {
	db          *pebble.DB
	config      *PebbleConfig
	bloomFilter *services.BloomFilter
	mu          sync.RWMutex
	started     atomic.Bool
	closed      atomic.Bool

	updateCount     atomic.Uint64
	queryCount      atomic.Uint64
	bloomHitCount   atomic.Uint64
	bloomMissCount  atomic.Uint64
	bloomCheckCount atomic.Uint64
}

func NewHolderIndexService(storagePath string) *HolderIndexService {
	config := DefaultPebbleConfig(storagePath)
	config.CacheSize = 128 << 20
	config.MemTableSize = 64 << 20

	bloomConfig := &services.BloomFilterConfig{
		ExpectedElements:  10000000,
		FalsePositiveRate: 0.01,
	}

	return &HolderIndexService{
		config:      config,
		bloomFilter: services.NewBloomFilter(bloomConfig),
	}
}

func (s *HolderIndexService) Start() error {
	if s.started.Load() {
		return nil
	}

	if s.closed.Load() {
		return ErrIndexClosed
	}

	opts := s.config.ToOptions()
	db, err := pebble.Open(s.config.StoragePath, opts)
	if err != nil {
		return fmt.Errorf("failed to open holder index db: %w", err)
	}

	s.db = db
	s.started.Store(true)
	return nil
}

func (s *HolderIndexService) Shutdown() error {
	if !s.started.Load() || s.closed.Load() {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.db != nil {
		if err := s.db.Close(); err != nil {
			return fmt.Errorf("failed to close holder index db: %w", err)
		}
	}

	s.closed.Store(true)
	s.started.Store(false)
	return nil
}

func (s *HolderIndexService) UpdateHolderBalance(ctx context.Context, owner, coinType string, balance uint64, numCoins uint32) error {
	if !s.started.Load() {
		return ErrServiceNotStarted
	}

	if owner == "" {
		return ErrInvalidOwner
	}

	if coinType == "" {
		return ErrInvalidCoinType
	}

	key := s.buildHolderKey(coinType, owner)
	value := s.encodeHolderBalance(balance, numCoins)

	s.mu.RLock()
	defer s.mu.RUnlock()

	if err := s.db.Set(key, value, pebble.Sync); err != nil {
		return fmt.Errorf("failed to update holder balance: %w", err)
	}

	bloomKey := s.buildBloomKey(owner, coinType)
	s.bloomFilter.Add(bloomKey)

	s.updateCount.Add(1)
	return nil
}

func (s *HolderIndexService) GetHolderBalance(ctx context.Context, owner, coinType string) (*HolderBalance, error) {
	if !s.started.Load() {
		return nil, ErrServiceNotStarted
	}

	if owner == "" {
		return nil, ErrInvalidOwner
	}

	if coinType == "" {
		return nil, ErrInvalidCoinType
	}

	key := s.buildHolderKey(coinType, owner)

	s.mu.RLock()
	defer s.mu.RUnlock()

	value, closer, err := s.db.Get(key)
	if err != nil {
		if err == pebble.ErrNotFound {
			return nil, ErrKeyNotFound
		}
		return nil, fmt.Errorf("failed to get holder balance: %w", err)
	}
	defer closer.Close()

	balance, numCoins := s.decodeHolderBalance(value)

	s.queryCount.Add(1)

	return &HolderBalance{
		Owner:        owner,
		CoinType:     coinType,
		TotalBalance: balance,
		NumCoins:     numCoins,
	}, nil
}

func (s *HolderIndexService) IndexTopHolder(ctx context.Context, coinType, owner string, balance uint64) error {
	if !s.started.Load() {
		return ErrServiceNotStarted
	}

	if coinType == "" {
		return ErrInvalidCoinType
	}

	if owner == "" {
		return ErrInvalidOwner
	}

	key := s.buildTopHolderKey(coinType, balance, owner)

	s.mu.RLock()
	defer s.mu.RUnlock()

	if err := s.db.Set(key, []byte{}, pebble.Sync); err != nil {
		return fmt.Errorf("failed to index top holder: %w", err)
	}

	return nil
}

func (s *HolderIndexService) RemoveTopHolder(ctx context.Context, coinType, owner string, balance uint64) error {
	if !s.started.Load() {
		return ErrServiceNotStarted
	}

	key := s.buildTopHolderKey(coinType, balance, owner)

	s.mu.RLock()
	defer s.mu.RUnlock()

	if err := s.db.Delete(key, pebble.Sync); err != nil {
		return fmt.Errorf("failed to remove top holder: %w", err)
	}

	return nil
}

func (s *HolderIndexService) GetTopHolders(ctx context.Context, coinType string, limit int) ([]*HolderBalance, error) {
	if !s.started.Load() {
		return nil, ErrServiceNotStarted
	}

	if coinType == "" {
		return nil, ErrInvalidCoinType
	}

	if limit <= 0 {
		limit = 100
	}

	prefix := []byte(TopHoldersPrefix + coinType + ":")

	s.mu.RLock()
	defer s.mu.RUnlock()

	iter, err := s.db.NewIter(&pebble.IterOptions{
		LowerBound: prefix,
		UpperBound: prefixUpperBound(prefix),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create iterator: %w", err)
	}
	defer iter.Close()

	holders := make([]*HolderBalance, 0, limit)

	iter.Last()
	for iter.Valid() && len(holders) < limit {
		key := iter.Key()
		balance, owner := s.parseTopHolderKey(key, coinType)

		holders = append(holders, &HolderBalance{
			Owner:        owner,
			CoinType:     coinType,
			TotalBalance: balance,
		})

		iter.Prev()
	}

	s.queryCount.Add(1)
	return holders, nil
}

func (s *HolderIndexService) UpdateCoinStats(ctx context.Context, coinType string, uniqueHolders, totalSupply uint64) error {
	if !s.started.Load() {
		return ErrServiceNotStarted
	}

	if coinType == "" {
		return ErrInvalidCoinType
	}

	key := []byte(CoinStatsPrefix + coinType)
	value := s.encodeCoinStats(uniqueHolders, totalSupply)

	s.mu.RLock()
	defer s.mu.RUnlock()

	if err := s.db.Set(key, value, pebble.Sync); err != nil {
		return fmt.Errorf("failed to update coin stats: %w", err)
	}

	return nil
}

func (s *HolderIndexService) GetCoinStats(ctx context.Context, coinType string) (*CoinTypeStats, error) {
	if !s.started.Load() {
		return nil, ErrServiceNotStarted
	}

	if coinType == "" {
		return nil, ErrInvalidCoinType
	}

	key := []byte(CoinStatsPrefix + coinType)

	s.mu.RLock()
	defer s.mu.RUnlock()

	value, closer, err := s.db.Get(key)
	if err != nil {
		if err == pebble.ErrNotFound {
			return nil, ErrKeyNotFound
		}
		return nil, fmt.Errorf("failed to get coin stats: %w", err)
	}
	defer closer.Close()

	uniqueHolders, totalSupply := s.decodeCoinStats(value)

	s.queryCount.Add(1)

	return &CoinTypeStats{
		CoinType:      coinType,
		UniqueHolders: uniqueHolders,
		TotalSupply:   totalSupply,
	}, nil
}

func (s *HolderIndexService) buildHolderKey(coinType, owner string) []byte {
	return []byte(HolderBalancePrefix + coinType + ":" + owner)
}

func (s *HolderIndexService) buildTopHolderKey(coinType string, balance uint64, owner string) []byte {
	balancePadded := fmt.Sprintf("%020d", balance)
	return []byte(TopHoldersPrefix + coinType + ":" + balancePadded + ":" + owner)
}

func (s *HolderIndexService) parseTopHolderKey(key []byte, coinType string) (uint64, string) {
	prefix := TopHoldersPrefix + coinType + ":"
	if !bytes.HasPrefix(key, []byte(prefix)) {
		return 0, ""
	}

	remaining := string(key[len(prefix):])
	if len(remaining) < 20 {
		return 0, ""
	}

	balanceStr := remaining[:20]
	owner := remaining[21:]

	var balance uint64
	fmt.Sscanf(balanceStr, "%020d", &balance)

	return balance, owner
}

func (s *HolderIndexService) encodeHolderBalance(balance uint64, numCoins uint32) []byte {
	buf := make([]byte, 12)
	binary.BigEndian.PutUint64(buf[0:8], balance)
	binary.BigEndian.PutUint32(buf[8:12], numCoins)
	return buf
}

func (s *HolderIndexService) decodeHolderBalance(data []byte) (uint64, uint32) {
	if len(data) < 12 {
		return 0, 0
	}
	balance := binary.BigEndian.Uint64(data[0:8])
	numCoins := binary.BigEndian.Uint32(data[8:12])
	return balance, numCoins
}

func (s *HolderIndexService) encodeCoinStats(uniqueHolders, totalSupply uint64) []byte {
	buf := make([]byte, 16)
	binary.BigEndian.PutUint64(buf[0:8], uniqueHolders)
	binary.BigEndian.PutUint64(buf[8:16], totalSupply)
	return buf
}

func (s *HolderIndexService) decodeCoinStats(data []byte) (uint64, uint64) {
	if len(data) < 16 {
		return 0, 0
	}
	uniqueHolders := binary.BigEndian.Uint64(data[0:8])
	totalSupply := binary.BigEndian.Uint64(data[8:16])
	return uniqueHolders, totalSupply
}

func (s *HolderIndexService) MayHaveCoins(ctx context.Context, owner, coinType string) bool {
	if !s.started.Load() {
		return false
	}

	if owner == "" || coinType == "" {
		return false
	}

	bloomKey := s.buildBloomKey(owner, coinType)
	s.bloomCheckCount.Add(1)

	mayHave := s.bloomFilter.Test(bloomKey)
	if mayHave {
		s.bloomHitCount.Add(1)
	} else {
		s.bloomMissCount.Add(1)
	}

	return mayHave
}

func (s *HolderIndexService) buildBloomKey(owner, coinType string) string {
	return owner + ":" + coinType
}

func (s *HolderIndexService) GetStats() map[string]uint64 {
	return map[string]uint64{
		"update_count":      s.updateCount.Load(),
		"query_count":       s.queryCount.Load(),
		"bloom_check_count": s.bloomCheckCount.Load(),
		"bloom_hit_count":   s.bloomHitCount.Load(),
		"bloom_miss_count":  s.bloomMissCount.Load(),
	}
}

func (s *HolderIndexService) GetBloomFilterStats() map[string]interface{} {
	if s.bloomFilter == nil {
		return nil
	}
	return s.bloomFilter.GetStats()
}
