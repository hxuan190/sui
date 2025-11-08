package node_services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/cockroachdb/pebble"
)

const (
	IndexKeySeparator = "||"
	TypeIndexPrefix   = "type:"
	OwnerIndexPrefix  = "owner:"
)

var (
	ErrInvalidObjectType = errors.New("invalid object type: cannot be empty")
	ErrInvalidOwner      = errors.New("invalid owner: cannot be empty")
	ErrIndexClosed       = errors.New("index service closed")
)

type TypeIndexService struct {
	db      *pebble.DB
	config  *PebbleConfig
	started atomic.Bool
	closed  atomic.Bool

	indexCount  atomic.Uint64
	deleteCount atomic.Uint64
	queryCount  atomic.Uint64
}

func NewTypeIndexService(storagePath string) *TypeIndexService {
	config := DefaultPebbleConfig(storagePath)
	config.CacheSize = 64 << 20
	config.MemTableSize = 32 << 20

	return &TypeIndexService{
		config: config,
	}
}

func (s *TypeIndexService) Start() error {
	if s.started.Load() {
		return nil
	}

	if s.closed.Load() {
		return ErrIndexClosed
	}

	opts := s.config.ToOptions()
	db, err := pebble.Open(s.config.StoragePath, opts)
	if err != nil {
		return fmt.Errorf("failed to open type index db: %w", err)
	}

	s.db = db
	s.started.Store(true)
	return nil
}

func (s *TypeIndexService) Shutdown() error {
	if !s.started.Load() || s.closed.Load() {
		return nil
	}

	if s.db != nil {
		if err := s.db.Close(); err != nil {
			return fmt.Errorf("failed to close type index db: %w", err)
		}
	}

	s.closed.Store(true)
	s.started.Store(false)
	return nil
}

func (s *TypeIndexService) IndexByType(objectType string, objectID []byte) error {
	if !s.started.Load() {
		return ErrServiceNotStarted
	}

	if objectType == "" {
		return ErrInvalidObjectType
	}

	if len(objectID) == 0 {
		return ErrInvalidKey
	}

	key := s.buildTypeIndexKey(objectType, objectID)
	if err := s.db.Set(key, []byte{}, pebble.Sync); err != nil {
		return fmt.Errorf("failed to index object: %w", err)
	}

	s.indexCount.Add(1)
	return nil
}

func (s *TypeIndexService) IndexByOwner(owner string, objectID []byte) error {
	if !s.started.Load() {
		return ErrServiceNotStarted
	}

	if owner == "" {
		return ErrInvalidOwner
	}

	if len(objectID) == 0 {
		return ErrInvalidKey
	}

	key := s.buildOwnerIndexKey(owner, objectID)
	if err := s.db.Set(key, []byte{}, pebble.Sync); err != nil {
		return fmt.Errorf("failed to index owner: %w", err)
	}

	s.indexCount.Add(1)
	return nil
}

func (s *TypeIndexService) DeleteIndex(objectType string, objectID []byte) error {
	if !s.started.Load() {
		return ErrServiceNotStarted
	}

	if objectType == "" {
		return ErrInvalidObjectType
	}

	if len(objectID) == 0 {
		return ErrInvalidKey
	}

	key := s.buildTypeIndexKey(objectType, objectID)
	if err := s.db.Delete(key, pebble.Sync); err != nil {
		return fmt.Errorf("failed to delete index: %w", err)
	}

	s.deleteCount.Add(1)
	return nil
}

func (s *TypeIndexService) DeleteOwnerIndex(owner string, objectID []byte) error {
	if !s.started.Load() {
		return ErrServiceNotStarted
	}

	if owner == "" {
		return ErrInvalidOwner
	}

	if len(objectID) == 0 {
		return ErrInvalidKey
	}

	key := s.buildOwnerIndexKey(owner, objectID)
	if err := s.db.Delete(key, pebble.Sync); err != nil {
		return fmt.Errorf("failed to delete owner index: %w", err)
	}

	s.deleteCount.Add(1)
	return nil
}

func (s *TypeIndexService) BatchIndex(items map[string][]byte) error {
	if !s.started.Load() {
		return ErrServiceNotStarted
	}

	if len(items) == 0 {
		return nil
	}

	batch := s.db.NewBatch()
	defer batch.Close()

	for objectType, objectID := range items {
		if objectType == "" {
			return ErrInvalidObjectType
		}
		if len(objectID) == 0 {
			return ErrInvalidKey
		}

		key := s.buildTypeIndexKey(objectType, objectID)
		if err := batch.Set(key, []byte{}, nil); err != nil {
			return fmt.Errorf("batch index error: %w", err)
		}
	}

	if err := batch.Commit(pebble.Sync); err != nil {
		return fmt.Errorf("batch commit error: %w", err)
	}

	s.indexCount.Add(uint64(len(items)))
	return nil
}

func (s *TypeIndexService) BatchIndexOwner(items map[string][]byte) error {
	if !s.started.Load() {
		return ErrServiceNotStarted
	}

	if len(items) == 0 {
		return nil
	}

	batch := s.db.NewBatch()
	defer batch.Close()

	for owner, objectID := range items {
		if owner == "" {
			return ErrInvalidOwner
		}
		if len(objectID) == 0 {
			return ErrInvalidKey
		}

		key := s.buildOwnerIndexKey(owner, objectID)
		if err := batch.Set(key, []byte{}, nil); err != nil {
			return fmt.Errorf("batch owner index error: %w", err)
		}
	}

	if err := batch.Commit(pebble.Sync); err != nil {
		return fmt.Errorf("batch commit error: %w", err)
	}

	s.indexCount.Add(uint64(len(items)))
	return nil
}

func (s *TypeIndexService) BatchDeleteIndex(items map[string][]byte) error {
	if !s.started.Load() {
		return ErrServiceNotStarted
	}

	if len(items) == 0 {
		return nil
	}

	batch := s.db.NewBatch()
	defer batch.Close()

	for objectType, objectID := range items {
		if objectType == "" {
			return ErrInvalidObjectType
		}
		if len(objectID) == 0 {
			return ErrInvalidKey
		}

		key := s.buildTypeIndexKey(objectType, objectID)
		if err := batch.Delete(key, nil); err != nil {
			return fmt.Errorf("batch delete error: %w", err)
		}
	}

	if err := batch.Commit(pebble.Sync); err != nil {
		return fmt.Errorf("batch commit error: %w", err)
	}

	s.deleteCount.Add(uint64(len(items)))
	return nil
}

func (s *TypeIndexService) BatchDeleteOwnerIndex(items map[string][]byte) error {
	if !s.started.Load() {
		return ErrServiceNotStarted
	}

	if len(items) == 0 {
		return nil
	}

	batch := s.db.NewBatch()
	defer batch.Close()

	for owner, objectID := range items {
		if owner == "" {
			return ErrInvalidOwner
		}
		if len(objectID) == 0 {
			return ErrInvalidKey
		}

		key := s.buildOwnerIndexKey(owner, objectID)
		if err := batch.Delete(key, nil); err != nil {
			return fmt.Errorf("batch delete owner index error: %w", err)
		}
	}

	if err := batch.Commit(pebble.Sync); err != nil {
		return fmt.Errorf("batch commit error: %w", err)
	}

	s.deleteCount.Add(uint64(len(items)))
	return nil
}

func (s *TypeIndexService) QueryByType(ctx context.Context, objectType string) ([][]byte, error) {
	if !s.started.Load() {
		return nil, ErrServiceNotStarted
	}

	if objectType == "" {
		return nil, ErrInvalidObjectType
	}

	prefix := []byte(TypeIndexPrefix + objectType + IndexKeySeparator)
	upperBound := prefixUpperBound(prefix)

	// Use optimized iterator options
	iter, err := s.db.NewIter(&pebble.IterOptions{
		LowerBound: prefix,
		UpperBound: upperBound,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create iterator: %w", err)
	}
	defer iter.Close()

	// Pre-allocate with estimated capacity
	objectIDs := make([][]byte, 0, 100)
	prefixStr := TypeIndexPrefix + objectType

	for iter.First(); iter.Valid(); iter.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		objectID := s.extractObjectIDFromKey(iter.Key(), prefixStr)
		if len(objectID) > 0 {
			// Copy to avoid iterator reuse issues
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

func (s *TypeIndexService) QueryByOwner(ctx context.Context, owner string) ([][]byte, error) {
	if !s.started.Load() {
		return nil, ErrServiceNotStarted
	}

	if owner == "" {
		return nil, ErrInvalidOwner
	}

	prefix := []byte(OwnerIndexPrefix + owner + IndexKeySeparator)

	iter, err := s.db.NewIter(&pebble.IterOptions{
		LowerBound: prefix,
		UpperBound: prefixUpperBound(prefix),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create iterator: %w", err)
	}
	defer iter.Close()

	var objectIDs [][]byte
	for iter.First(); iter.Valid(); iter.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		objectID := s.extractObjectIDFromKey(iter.Key(), OwnerIndexPrefix+owner)
		if len(objectID) > 0 {
			objectIDs = append(objectIDs, objectID)
		}
	}

	if err := iter.Error(); err != nil {
		return nil, fmt.Errorf("iterator error: %w", err)
	}

	s.queryCount.Add(1)
	return objectIDs, nil
}

func (s *TypeIndexService) QueryByTypeStream(ctx context.Context, objectType string) (<-chan []byte, <-chan error) {
	objectIDCh := make(chan []byte, 100)
	errCh := make(chan error, 1)

	go func() {
		defer close(objectIDCh)
		defer close(errCh)

		if !s.started.Load() {
			errCh <- ErrServiceNotStarted
			return
		}

		if objectType == "" {
			errCh <- ErrInvalidObjectType
			return
		}

		prefix := []byte(TypeIndexPrefix + objectType + IndexKeySeparator)

		iter, err := s.db.NewIter(&pebble.IterOptions{
			LowerBound: prefix,
			UpperBound: prefixUpperBound(prefix),
		})
		if err != nil {
			errCh <- fmt.Errorf("failed to create iterator: %w", err)
			return
		}
		defer iter.Close()

		for iter.First(); iter.Valid(); iter.Next() {
			select {
			case <-ctx.Done():
				errCh <- ctx.Err()
				return
			default:
			}

			objectID := s.extractObjectIDFromKey(iter.Key(), TypeIndexPrefix+objectType)
			if len(objectID) > 0 {
				objectIDCh <- objectID
			}
		}

		if err := iter.Error(); err != nil {
			errCh <- fmt.Errorf("iterator error: %w", err)
		}

		s.queryCount.Add(1)
	}()

	return objectIDCh, errCh
}

func (s *TypeIndexService) QueryByOwnerStream(ctx context.Context, owner string) (<-chan []byte, <-chan error) {
	objectIDCh := make(chan []byte, 100)
	errCh := make(chan error, 1)

	go func() {
		defer close(objectIDCh)
		defer close(errCh)

		if !s.started.Load() {
			errCh <- ErrServiceNotStarted
			return
		}

		if owner == "" {
			errCh <- ErrInvalidOwner
			return
		}

		prefix := []byte(OwnerIndexPrefix + owner + IndexKeySeparator)

		iter, err := s.db.NewIter(&pebble.IterOptions{
			LowerBound: prefix,
			UpperBound: prefixUpperBound(prefix),
		})
		if err != nil {
			errCh <- fmt.Errorf("failed to create iterator: %w", err)
			return
		}
		defer iter.Close()

		for iter.First(); iter.Valid(); iter.Next() {
			select {
			case <-ctx.Done():
				errCh <- ctx.Err()
				return
			default:
			}

			objectID := s.extractObjectIDFromKey(iter.Key(), OwnerIndexPrefix+owner)
			if len(objectID) > 0 {
				objectIDCh <- objectID
			}
		}

		if err := iter.Error(); err != nil {
			errCh <- fmt.Errorf("iterator error: %w", err)
		}

		s.queryCount.Add(1)
	}()

	return objectIDCh, errCh
}

func (s *TypeIndexService) CountByType(objectType string) (uint64, error) {
	if !s.started.Load() {
		return 0, ErrServiceNotStarted
	}

	if objectType == "" {
		return 0, ErrInvalidObjectType
	}

	prefix := []byte(TypeIndexPrefix + objectType + IndexKeySeparator)

	// Optimized iterator for counting - only iterate keys, no value reads
	iter, err := s.db.NewIter(&pebble.IterOptions{
		LowerBound: prefix,
		UpperBound: prefixUpperBound(prefix),
	})
	if err != nil {
		return 0, fmt.Errorf("failed to create iterator: %w", err)
	}
	defer iter.Close()

	var count uint64
	// Use SeekGE for efficient start position
	for valid := iter.SeekGE(prefix); valid; valid = iter.Next() {
		count++
	}

	if err := iter.Error(); err != nil {
		return 0, fmt.Errorf("iterator error: %w", err)
	}

	return count, nil
}

func (s *TypeIndexService) CountByOwner(owner string) (uint64, error) {
	if !s.started.Load() {
		return 0, ErrServiceNotStarted
	}

	if owner == "" {
		return 0, ErrInvalidOwner
	}

	prefix := []byte(OwnerIndexPrefix + owner + IndexKeySeparator)

	iter, err := s.db.NewIter(&pebble.IterOptions{
		LowerBound: prefix,
		UpperBound: prefixUpperBound(prefix),
	})
	if err != nil {
		return 0, fmt.Errorf("failed to create iterator: %w", err)
	}
	defer iter.Close()

	var count uint64
	for iter.First(); iter.Valid(); iter.Next() {
		count++
	}

	if err := iter.Error(); err != nil {
		return 0, fmt.Errorf("iterator error: %w", err)
	}

	return count, nil
}

func (s *TypeIndexService) GetStats() map[string]uint64 {
	return map[string]uint64{
		"index_count":  s.indexCount.Load(),
		"delete_count": s.deleteCount.Load(),
		"query_count":  s.queryCount.Load(),
	}
}

func (s *TypeIndexService) IsStarted() bool {
	return s.started.Load()
}

func (s *TypeIndexService) IsClosed() bool {
	return s.closed.Load()
}

func (s *TypeIndexService) buildTypeIndexKey(objectType string, objectID []byte) []byte {
	key := make([]byte, 0, len(TypeIndexPrefix)+len(objectType)+len(IndexKeySeparator)+len(objectID))
	key = append(key, []byte(TypeIndexPrefix)...)
	key = append(key, []byte(objectType)...)
	key = append(key, []byte(IndexKeySeparator)...)
	key = append(key, objectID...)
	return key
}

func (s *TypeIndexService) buildOwnerIndexKey(owner string, objectID []byte) []byte {
	key := make([]byte, 0, len(OwnerIndexPrefix)+len(owner)+len(IndexKeySeparator)+len(objectID))
	key = append(key, []byte(OwnerIndexPrefix)...)
	key = append(key, []byte(owner)...)
	key = append(key, []byte(IndexKeySeparator)...)
	key = append(key, objectID...)
	return key
}

func (s *TypeIndexService) extractObjectIDFromKey(indexKey []byte, prefix string) []byte {
	fullPrefix := prefix + IndexKeySeparator
	if !bytes.HasPrefix(indexKey, []byte(fullPrefix)) {
		return nil
	}

	objectID := indexKey[len(fullPrefix):]
	result := make([]byte, len(objectID))
	copy(result, objectID)
	return result
}
