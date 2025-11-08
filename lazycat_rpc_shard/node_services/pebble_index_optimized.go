package node_services

import (
	"context"
	"fmt"

	"github.com/cockroachdb/pebble"
)

// QueryByTypeBatch performs batched iteration for large result sets
func (s *TypeIndexService) QueryByTypeBatch(ctx context.Context, objectType string, batchSize int) ([][]byte, error) {
	if !s.started.Load() {
		return nil, ErrServiceNotStarted
	}

	if objectType == "" {
		return nil, ErrInvalidObjectType
	}

	if batchSize <= 0 {
		batchSize = 1000
	}

	prefix := []byte(TypeIndexPrefix + objectType + IndexKeySeparator)

	iter, err := s.db.NewIter(&pebble.IterOptions{
		LowerBound: prefix,
		UpperBound: prefixUpperBound(prefix),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create iterator: %w", err)
	}
	defer iter.Close()

	// Pre-allocate result slice
	objectIDs := make([][]byte, 0, batchSize)
	prefixStr := TypeIndexPrefix + objectType

	// Use batch iterator for efficient processing
	batchIter := NewBatchIterator(iter, batchSize)
	defer batchIter.Close()

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		keys, hasMore := batchIter.NextBatch()
		if len(keys) == 0 {
			break
		}

		for _, key := range keys {
			objectID := s.extractObjectIDFromKey(key, prefixStr)
			if len(objectID) > 0 {
				objectIDs = append(objectIDs, objectID)
			}
		}

		if !hasMore {
			break
		}
	}

	if err := iter.Error(); err != nil {
		return nil, fmt.Errorf("iterator error: %w", err)
	}

	s.queryCount.Add(1)
	return objectIDs, nil
}

// QueryByTypeWithLimit performs optimized query with result limit
func (s *TypeIndexService) QueryByTypeWithLimit(ctx context.Context, objectType string, limit int) ([][]byte, error) {
	if !s.started.Load() {
		return nil, ErrServiceNotStarted
	}

	if objectType == "" {
		return nil, ErrInvalidObjectType
	}

	if limit <= 0 {
		limit = 100
	}

	prefix := []byte(TypeIndexPrefix + objectType + IndexKeySeparator)

	iter, err := s.db.NewIter(&pebble.IterOptions{
		LowerBound: prefix,
		UpperBound: prefixUpperBound(prefix),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create iterator: %w", err)
	}
	defer iter.Close()

	// Pre-allocate exact capacity
	objectIDs := make([][]byte, 0, limit)
	prefixStr := TypeIndexPrefix + objectType

	for iter.First(); iter.Valid() && len(objectIDs) < limit; iter.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		objectID := s.extractObjectIDFromKey(iter.Key(), prefixStr)
		if len(objectID) > 0 {
			idCopy := make([]byte, len(objectID))
			copy(idCopy, objectID)
			objectIDs = append(objectIDs, idCopy)
		}
	}

	if err := iter.Error(); err != nil {
		return nil, fmt.Errorf("iterator error: %w", err)
	}

	s.queryCount.Add(1)
	return objectIDs, nil
}

// CountByTypeOptimized performs optimized counting without allocations
func (s *TypeIndexService) CountByTypeOptimized(objectType string) (uint64, error) {
	if !s.started.Load() {
		return 0, ErrServiceNotStarted
	}

	if objectType == "" {
		return 0, ErrInvalidObjectType
	}

	prefix := []byte(TypeIndexPrefix + objectType + IndexKeySeparator)

	iter, err := s.db.NewIter(&pebble.IterOptions{
		LowerBound: prefix,
		UpperBound: prefixUpperBound(prefix),
	})
	if err != nil {
		return 0, fmt.Errorf("failed to create iterator: %w", err)
	}
	defer iter.Close()

	var count uint64
	// Batch counting for better performance
	const countBatch = 10000
	for valid := iter.SeekGE(prefix); valid; {
		batchCount := 0
		for batchCount < countBatch && valid {
			count++
			batchCount++
			valid = iter.Next()
		}
	}

	if err := iter.Error(); err != nil {
		return 0, fmt.Errorf("iterator error: %w", err)
	}

	return count, nil
}
