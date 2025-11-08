package node_services

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/cockroachdb/pebble"
)

var (
	ErrServiceNotStarted = errors.New("pebble service not started")
	ErrServiceClosed     = errors.New("pebble service closed")
	ErrKeyNotFound       = errors.New("key not found")
	ErrInvalidKey        = errors.New("invalid key: cannot be empty")
	ErrInvalidValue      = errors.New("invalid value: cannot be nil")
)

type PebbleService struct {
	db         *pebble.DB
	config     *PebbleConfig
	cache      *LRUCache
	compressor Compressor

	started atomic.Bool
	closed  atomic.Bool
	mu      sync.RWMutex

	getCount        atomic.Uint64
	setCount        atomic.Uint64
	deleteCount     atomic.Uint64
	batchCount      atomic.Uint64
	cacheHits       atomic.Uint64
	cacheMisses     atomic.Uint64
	compressedBytes atomic.Uint64
	rawBytes        atomic.Uint64
}

func NewPebbleService(config *PebbleConfig) *PebbleService {
	if config == nil {
		config = DefaultPebbleConfig("./pebble_data")
	}

	cacheSize := 64 << 20
	if config.CacheSize > 0 {
		cacheSize = int(config.CacheSize / 2)
	}

	return &PebbleService{
		config:     config,
		cache:      NewLRUCache(cacheSize),
		compressor: &NoopCompressor{},
	}
}

func NewPebbleServiceWithCompression(config *PebbleConfig, compressionLevel int) *PebbleService {
	svc := NewPebbleService(config)
	svc.compressor = NewGzipCompressor(compressionLevel)
	return svc
}

func (s *PebbleService) Start() error {
	if s.started.Load() {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed.Load() {
		return ErrServiceClosed
	}

	opts := s.config.ToOptions()
	db, err := pebble.Open(s.config.StoragePath, opts)
	if err != nil {
		return fmt.Errorf("failed to open pebble db: %w", err)
	}

	s.db = db
	s.started.Store(true)
	return nil
}

func (s *PebbleService) Shutdown() error {
	if !s.started.Load() || s.closed.Load() {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.db != nil {
		if err := s.db.Close(); err != nil {
			return fmt.Errorf("failed to close pebble db: %w", err)
		}
	}

	s.closed.Store(true)
	s.started.Store(false)
	return nil
}

func (s *PebbleService) Get(key []byte) ([]byte, error) {
	if !s.started.Load() {
		return nil, ErrServiceNotStarted
	}

	if len(key) == 0 {
		return nil, ErrInvalidKey
	}

	keyStr := string(key)
	if value, ok := s.cache.Get(keyStr); ok {
		s.cacheHits.Add(1)
		s.getCount.Add(1)
		return value, nil
	}

	s.cacheMisses.Add(1)

	s.mu.RLock()
	defer s.mu.RUnlock()

	value, closer, err := s.db.Get(key)
	if err != nil {
		if err == pebble.ErrNotFound {
			return nil, ErrKeyNotFound
		}
		return nil, fmt.Errorf("pebble get error: %w", err)
	}

	compressed := make([]byte, len(value))
	copy(compressed, value)

	if err := closer.Close(); err != nil {
		return nil, fmt.Errorf("failed to close closer: %w", err)
	}

	result, err := s.compressor.Decompress(compressed)
	if err != nil {
		return nil, fmt.Errorf("decompression error: %w", err)
	}

	s.cache.Set(keyStr, result)
	s.getCount.Add(1)
	return result, nil
}

func (s *PebbleService) Set(key, value []byte) error {
	if !s.started.Load() {
		return ErrServiceNotStarted
	}

	if len(key) == 0 {
		return ErrInvalidKey
	}

	if value == nil {
		return ErrInvalidValue
	}

	compressed, err := s.compressor.Compress(value)
	if err != nil {
		return fmt.Errorf("compression error: %w", err)
	}

	s.rawBytes.Add(uint64(len(value)))
	s.compressedBytes.Add(uint64(len(compressed)))

	s.mu.RLock()
	defer s.mu.RUnlock()

	if err := s.db.Set(key, compressed, pebble.Sync); err != nil {
		return fmt.Errorf("pebble set error: %w", err)
	}

	s.cache.Set(string(key), value)
	s.setCount.Add(1)
	return nil
}

func (s *PebbleService) Delete(key []byte) error {
	if !s.started.Load() {
		return ErrServiceNotStarted
	}

	if len(key) == 0 {
		return ErrInvalidKey
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	if err := s.db.Delete(key, pebble.Sync); err != nil {
		return fmt.Errorf("pebble delete error: %w", err)
	}

	s.cache.Delete(string(key))
	s.deleteCount.Add(1)
	return nil
}

func (s *PebbleService) Has(key []byte) (bool, error) {
	if !s.started.Load() {
		return false, ErrServiceNotStarted
	}

	if len(key) == 0 {
		return false, ErrInvalidKey
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	_, closer, err := s.db.Get(key)
	if err != nil {
		if err == pebble.ErrNotFound {
			return false, nil
		}
		return false, fmt.Errorf("pebble has error: %w", err)
	}

	closer.Close()
	return true, nil
}

func (s *PebbleService) BatchSet(items map[string][]byte) error {
	if !s.started.Load() {
		return ErrServiceNotStarted
	}

	if len(items) == 0 {
		return nil
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	batch := s.db.NewBatch()
	defer batch.Close()

	for key, value := range items {
		if len(key) == 0 {
			return ErrInvalidKey
		}
		if value == nil {
			return ErrInvalidValue
		}

		compressed, err := s.compressor.Compress(value)
		if err != nil {
			return fmt.Errorf("compression error for key %s: %w", key, err)
		}

		s.rawBytes.Add(uint64(len(value)))
		s.compressedBytes.Add(uint64(len(compressed)))

		if err := batch.Set([]byte(key), compressed, nil); err != nil {
			return fmt.Errorf("batch set error for key %s: %w", key, err)
		}
	}

	if err := batch.Commit(pebble.Sync); err != nil {
		return fmt.Errorf("batch commit error: %w", err)
	}

	for key, value := range items {
		s.cache.Set(key, value)
	}

	s.batchCount.Add(1)
	s.setCount.Add(uint64(len(items)))
	return nil
}

func (s *PebbleService) BatchDelete(keys [][]byte) error {
	if !s.started.Load() {
		return ErrServiceNotStarted
	}

	if len(keys) == 0 {
		return nil
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	batch := s.db.NewBatch()
	defer batch.Close()

	for _, key := range keys {
		if len(key) == 0 {
			return ErrInvalidKey
		}
		if err := batch.Delete(key, nil); err != nil {
			return fmt.Errorf("batch delete error: %w", err)
		}
	}

	if err := batch.Commit(pebble.Sync); err != nil {
		return fmt.Errorf("batch commit error: %w", err)
	}

	for _, key := range keys {
		s.cache.Delete(string(key))
	}

	s.batchCount.Add(1)
	s.deleteCount.Add(uint64(len(keys)))
	return nil
}

func (s *PebbleService) GetMetrics() *pebble.Metrics {
	if !s.started.Load() {
		return nil
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.db.Metrics()
}

func (s *PebbleService) GetStats() map[string]uint64 {
	cacheStats := s.cache.GetStats()
	rawBytes := s.rawBytes.Load()
	compressedBytes := s.compressedBytes.Load()
	compressionRatio := uint64(0)
	if rawBytes > 0 {
		compressionRatio = uint64(float64(compressedBytes) / float64(rawBytes) * 100)
	}

	return map[string]uint64{
		"get_count":         s.getCount.Load(),
		"set_count":         s.setCount.Load(),
		"delete_count":      s.deleteCount.Load(),
		"batch_count":       s.batchCount.Load(),
		"cache_hits":        cacheStats.Hits,
		"cache_misses":      cacheStats.Misses,
		"cache_evicts":      cacheStats.Evicts,
		"cache_items":       cacheStats.Items,
		"cache_size":        cacheStats.Size,
		"cache_hitrate":     uint64(cacheStats.HitRate() * 100),
		"raw_bytes":         rawBytes,
		"compressed_bytes":  compressedBytes,
		"compression_ratio": compressionRatio,
	}
}

func (s *PebbleService) GetCacheStats() LRUCacheStats {
	return s.cache.GetStats()
}

func (s *PebbleService) ClearCache() {
	s.cache.Clear()
}

func (s *PebbleService) Compact(start, end []byte) error {
	if !s.started.Load() {
		return ErrServiceNotStarted
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	if err := s.db.Compact(start, end, true); err != nil {
		return fmt.Errorf("compact error: %w", err)
	}

	return nil
}

func (s *PebbleService) IsStarted() bool {
	return s.started.Load()
}

func (s *PebbleService) IsClosed() bool {
	return s.closed.Load()
}

func (s *PebbleService) GetStoragePath() string {
	return s.config.StoragePath
}
