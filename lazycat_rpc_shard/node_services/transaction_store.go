package node_services

import (
	"context"
	"encoding/binary"
	"fmt"
	"sync"
	"sync/atomic"

	json "github.com/bytedance/sonic"
	"github.com/cockroachdb/pebble"
	pb "github.com/hxuan190/guppy_rpc/proto/sui/rpc/v2"
	"github.com/rs/zerolog/log"
)

// TransactionStore provides a local cache for recent transactions with LRU eviction
// based on checkpoint numbers. Stores transactions in PebbleDB with checkpoint-based indexing.
type TransactionStore struct {
	db             *pebble.DB
	maxCheckpoints uint64 // Max number of checkpoints to cache
	maxStorageSize uint64 // Max storage size in bytes

	// Metrics
	txCount          atomic.Uint64
	oldestCheckpoint atomic.Uint64
	newestCheckpoint atomic.Uint64
	cacheHits        atomic.Uint64
	cacheMisses      atomic.Uint64

	mu sync.RWMutex
}

// Storage key prefixes
const (
	txPrefix         = "tx:"       // tx:{digest} -> transaction data
	checkpointPrefix = "cp:"       // cp:{checkpoint}:tx:{digest} -> empty (index)
	metaPrefix       = "meta:"     // meta:{key} -> value
	metaOldest       = "oldest_cp" // oldest checkpoint number
	metaNewest       = "newest_cp" // newest checkpoint number
	metaTxCount      = "tx_count"  // total transaction count
)

const (
	// DefaultMaxCheckpoints is the default number of checkpoints to cache
	DefaultMaxCheckpoints = 1000
	// DefaultMaxStorageSize is the default max storage size (100MB)
	DefaultMaxStorageSize = 100 * 1024 * 1024
)

// CacheStats holds statistics about the transaction cache
type CacheStats struct {
	TransactionCount uint64
	OldestCheckpoint uint64
	NewestCheckpoint uint64
	CacheHits        uint64
	CacheMisses      uint64
	HitRate          float64
	StorageSize      uint64
}

// NewTransactionStore creates a new transaction store with PebbleDB
func NewTransactionStore(dbPath string, maxCheckpoints uint64, maxStorageSize uint64) (*TransactionStore, error) {
	if maxCheckpoints == 0 {
		maxCheckpoints = DefaultMaxCheckpoints
	}
	if maxStorageSize == 0 {
		maxStorageSize = DefaultMaxStorageSize
	}

	opts := &pebble.Options{
		Cache:                       pebble.NewCache(8 * 1024 * 1024), // 8MB cache
		MemTableSize:                4 * 1024 * 1024,                  // 4MB memtable
		MemTableStopWritesThreshold: 4,
		MaxConcurrentCompactions:    func() int { return 2 },
	}

	db, err := pebble.Open(dbPath, opts)
	if err != nil {
		return nil, fmt.Errorf("failed to open transaction store: %w", err)
	}

	store := &TransactionStore{
		db:             db,
		maxCheckpoints: maxCheckpoints,
		maxStorageSize: maxStorageSize,
	}

	// Load metadata from disk
	if err := store.loadMetadata(); err != nil {
		log.Warn().Err(err).Msg("Failed to load transaction store metadata, starting fresh")
	}

	log.Info().
		Str("path", dbPath).
		Uint64("max_checkpoints", maxCheckpoints).
		Uint64("max_storage_mb", maxStorageSize/(1024*1024)).
		Msg("TransactionStore initialized")

	return store, nil
}

// Store stores a transaction in the cache with checkpoint association
func (s *TransactionStore) Store(checkpoint uint64, digest string, tx *pb.Transaction) error {
	if digest == "" {
		return fmt.Errorf("transaction digest cannot be empty")
	}
	if tx == nil {
		return fmt.Errorf("transaction cannot be nil")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Serialize transaction to JSON
	txData, err := json.Marshal(tx)
	if err != nil {
		return fmt.Errorf("failed to marshal transaction: %w", err)
	}

	batch := s.db.NewBatch()
	defer batch.Close()

	// Store transaction data: tx:{digest} -> transaction JSON
	txKey := []byte(txPrefix + digest)
	if err := batch.Set(txKey, txData, pebble.Sync); err != nil {
		return fmt.Errorf("failed to store transaction: %w", err)
	}

	// Store checkpoint index: cp:{checkpoint}:tx:{digest} -> empty
	cpKey := []byte(fmt.Sprintf("%s%d:tx:%s", checkpointPrefix, checkpoint, digest))
	if err := batch.Set(cpKey, []byte{}, pebble.Sync); err != nil {
		return fmt.Errorf("failed to store checkpoint index: %w", err)
	}

	// Commit batch
	if err := batch.Commit(pebble.Sync); err != nil {
		return fmt.Errorf("failed to commit transaction batch: %w", err)
	}

	// Update metadata
	s.updateMetadataAfterStore(checkpoint)

	log.Debug().
		Uint64("checkpoint", checkpoint).
		Str("digest", digest).
		Int("size_bytes", len(txData)).
		Msg("Stored transaction")

	return nil
}

// Get retrieves a transaction by digest
func (s *TransactionStore) Get(ctx context.Context, digest string) (*pb.Transaction, error) {
	if digest == "" {
		s.cacheMisses.Add(1)
		return nil, fmt.Errorf("transaction digest cannot be empty")
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	// Check context cancellation
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	txKey := []byte(txPrefix + digest)
	txData, closer, err := s.db.Get(txKey)
	if err != nil {
		if err == pebble.ErrNotFound {
			s.cacheMisses.Add(1)
			return nil, nil // Not found in cache
		}
		return nil, fmt.Errorf("failed to get transaction: %w", err)
	}
	defer closer.Close()

	// Deserialize transaction
	var tx pb.Transaction
	if err := json.Unmarshal(txData, &tx); err != nil {
		return nil, fmt.Errorf("failed to unmarshal transaction: %w", err)
	}

	s.cacheHits.Add(1)

	log.Debug().
		Str("digest", digest).
		Msg("Retrieved transaction from cache")

	return &tx, nil
}

// CleanupOldCheckpoints removes transactions from old checkpoints to maintain cache size
func (s *TransactionStore) CleanupOldCheckpoints(latestCheckpoint uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	oldestCP := s.oldestCheckpoint.Load()

	// Calculate how many checkpoints to keep
	if latestCheckpoint <= s.maxCheckpoints {
		// Not enough checkpoints to trigger cleanup
		return nil
	}

	targetOldest := latestCheckpoint - s.maxCheckpoints
	if targetOldest <= oldestCP {
		// Already cleaned up
		return nil
	}

	log.Info().
		Uint64("latest_checkpoint", latestCheckpoint).
		Uint64("current_oldest", oldestCP).
		Uint64("target_oldest", targetOldest).
		Msg("Starting checkpoint cleanup")

	batch := s.db.NewBatch()
	defer batch.Close()

	deletedCount := 0

	// Iterate through old checkpoints and delete
	for cp := oldestCP; cp < targetOldest; cp++ {
		// Find all transactions in this checkpoint
		prefix := []byte(fmt.Sprintf("%s%d:tx:", checkpointPrefix, cp))
		iter, err := s.db.NewIter(&pebble.IterOptions{
			LowerBound: prefix,
			UpperBound: nextPrefix(prefix),
		})
		if err != nil {
			return fmt.Errorf("failed to create iterator: %w", err)
		}

		for iter.First(); iter.Valid(); iter.Next() {
			// Extract digest from checkpoint index key
			// Format: cp:{checkpoint}:tx:{digest}
			key := string(iter.Key())
			digest := key[len(string(prefix)):]

			// Delete transaction data
			txKey := []byte(txPrefix + digest)
			if err := batch.Delete(txKey, pebble.Sync); err != nil {
				iter.Close()
				return fmt.Errorf("failed to delete transaction: %w", err)
			}

			// Delete checkpoint index
			if err := batch.Delete(iter.Key(), pebble.Sync); err != nil {
				iter.Close()
				return fmt.Errorf("failed to delete checkpoint index: %w", err)
			}

			deletedCount++
		}

		if err := iter.Close(); err != nil {
			return fmt.Errorf("failed to close iterator: %w", err)
		}
	}

	// Commit deletions
	if err := batch.Commit(pebble.Sync); err != nil {
		return fmt.Errorf("failed to commit cleanup batch: %w", err)
	}

	// Update metadata
	s.oldestCheckpoint.Store(targetOldest)
	currentCount := s.txCount.Load()
	if uint64(deletedCount) < currentCount {
		s.txCount.Store(currentCount - uint64(deletedCount))
	} else {
		s.txCount.Store(0)
	}

	if err := s.saveMetadata(); err != nil {
		log.Warn().Err(err).Msg("Failed to save metadata after cleanup")
	}

	log.Info().
		Int("deleted_transactions", deletedCount).
		Uint64("new_oldest_checkpoint", targetOldest).
		Msg("Checkpoint cleanup completed")

	return nil
}

// GetStats returns current cache statistics
func (s *TransactionStore) GetStats() *CacheStats {
	s.mu.RLock()
	defer s.mu.RUnlock()

	hits := s.cacheHits.Load()
	misses := s.cacheMisses.Load()
	total := hits + misses
	hitRate := 0.0
	if total > 0 {
		hitRate = float64(hits) / float64(total)
	}

	// Estimate storage size
	storageSize := uint64(0)
	if s.db != nil {
		metrics := s.db.Metrics()
		storageSize = metrics.DiskSpaceUsage()
	}

	return &CacheStats{
		TransactionCount: s.txCount.Load(),
		OldestCheckpoint: s.oldestCheckpoint.Load(),
		NewestCheckpoint: s.newestCheckpoint.Load(),
		CacheHits:        hits,
		CacheMisses:      misses,
		HitRate:          hitRate,
		StorageSize:      storageSize,
	}
}

// Close closes the transaction store
func (s *TransactionStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.saveMetadata(); err != nil {
		log.Warn().Err(err).Msg("Failed to save metadata on close")
	}

	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

// updateMetadataAfterStore updates metadata counters after storing a transaction
func (s *TransactionStore) updateMetadataAfterStore(checkpoint uint64) {
	// Update transaction count
	s.txCount.Add(1)

	// Update checkpoint range
	oldest := s.oldestCheckpoint.Load()
	if oldest == 0 || checkpoint < oldest {
		s.oldestCheckpoint.Store(checkpoint)
	}

	newest := s.newestCheckpoint.Load()
	if checkpoint > newest {
		s.newestCheckpoint.Store(checkpoint)
	}
}

// loadMetadata loads metadata from disk
func (s *TransactionStore) loadMetadata() error {
	// Load oldest checkpoint
	if val, err := s.getMetaUint64(metaOldest); err == nil {
		s.oldestCheckpoint.Store(val)
	}

	// Load newest checkpoint
	if val, err := s.getMetaUint64(metaNewest); err == nil {
		s.newestCheckpoint.Store(val)
	}

	// Load transaction count
	if val, err := s.getMetaUint64(metaTxCount); err == nil {
		s.txCount.Store(val)
	}

	return nil
}

// saveMetadata saves metadata to disk
func (s *TransactionStore) saveMetadata() error {
	batch := s.db.NewBatch()
	defer batch.Close()

	// Save oldest checkpoint
	if err := s.setMetaUint64(batch, metaOldest, s.oldestCheckpoint.Load()); err != nil {
		return err
	}

	// Save newest checkpoint
	if err := s.setMetaUint64(batch, metaNewest, s.newestCheckpoint.Load()); err != nil {
		return err
	}

	// Save transaction count
	if err := s.setMetaUint64(batch, metaTxCount, s.txCount.Load()); err != nil {
		return err
	}

	return batch.Commit(pebble.Sync)
}

// getMetaUint64 retrieves a uint64 metadata value
func (s *TransactionStore) getMetaUint64(key string) (uint64, error) {
	metaKey := []byte(metaPrefix + key)
	data, closer, err := s.db.Get(metaKey)
	if err != nil {
		return 0, err
	}
	defer closer.Close()

	if len(data) != 8 {
		return 0, fmt.Errorf("invalid metadata size")
	}

	return binary.BigEndian.Uint64(data), nil
}

// setMetaUint64 stores a uint64 metadata value
func (s *TransactionStore) setMetaUint64(batch *pebble.Batch, key string, value uint64) error {
	metaKey := []byte(metaPrefix + key)
	data := make([]byte, 8)
	binary.BigEndian.PutUint64(data, value)
	return batch.Set(metaKey, data, pebble.Sync)
}

// nextPrefix returns the next prefix for range iteration
func nextPrefix(prefix []byte) []byte {
	next := make([]byte, len(prefix))
	copy(next, prefix)
	for i := len(next) - 1; i >= 0; i-- {
		if next[i] < 0xff {
			next[i]++
			return next
		}
		next[i] = 0
	}
	return nil // No upper bound (iterate to end)
}
