package node_services

import (
	"sync"

	"github.com/cockroachdb/pebble"
)

// IteratorPool manages a pool of reusable iterators
type IteratorPool struct {
	db   *pebble.DB
	pool sync.Pool
}

// NewIteratorPool creates a new iterator pool
func NewIteratorPool(db *pebble.DB) *IteratorPool {
	return &IteratorPool{
		db: db,
		pool: sync.Pool{
			New: func() interface{} {
				return &IteratorWrapper{
					opts: &pebble.IterOptions{},
				}
			},
		},
	}
}

// IteratorWrapper wraps a pebble iterator with options
type IteratorWrapper struct {
	iter *pebble.Iterator
	opts *pebble.IterOptions
}

// Get retrieves an iterator from the pool with the given options
func (p *IteratorPool) Get(opts *pebble.IterOptions) (*pebble.Iterator, error) {
	wrapper := p.pool.Get().(*IteratorWrapper)

	// Update options
	wrapper.opts.LowerBound = opts.LowerBound
	wrapper.opts.UpperBound = opts.UpperBound
	wrapper.opts.TableFilter = opts.TableFilter

	// Create new iterator with options
	iter, err := p.db.NewIter(wrapper.opts)
	if err != nil {
		p.pool.Put(wrapper)
		return nil, err
	}

	wrapper.iter = iter
	return iter, nil
}

// Put returns an iterator to the pool
func (p *IteratorPool) Put(iter *pebble.Iterator) {
	if iter != nil {
		iter.Close()
	}
	// Note: We don't pool the actual iterator, just the wrapper
	// PebbleDB iterators should be closed after use
}

// OptimizedIterOptions returns optimized iterator options for range scans
func OptimizedIterOptions(lowerBound, upperBound []byte) *pebble.IterOptions {
	return &pebble.IterOptions{
		LowerBound: lowerBound,
		UpperBound: upperBound,
		// Use table filter to skip SSTs that don't contain our range
		TableFilter: func(userProps map[string]string) bool {
			return true // Can be optimized based on key range
		},
	}
}

// BatchIterator provides optimized batch iteration
type BatchIterator struct {
	iter      *pebble.Iterator
	batchSize int
	buffer    [][]byte
}

// NewBatchIterator creates a new batch iterator
func NewBatchIterator(iter *pebble.Iterator, batchSize int) *BatchIterator {
	if batchSize <= 0 {
		batchSize = 1000
	}
	return &BatchIterator{
		iter:      iter,
		batchSize: batchSize,
		buffer:    make([][]byte, 0, batchSize),
	}
}

// NextBatch returns the next batch of keys
func (b *BatchIterator) NextBatch() ([][]byte, bool) {
	b.buffer = b.buffer[:0] // Reset buffer

	for len(b.buffer) < b.batchSize && b.iter.Valid() {
		// Copy key to avoid iterator reuse issues
		key := make([]byte, len(b.iter.Key()))
		copy(key, b.iter.Key())
		b.buffer = append(b.buffer, key)
		b.iter.Next()
	}

	return b.buffer, b.iter.Valid() || len(b.buffer) > 0
}

// Close closes the underlying iterator
func (b *BatchIterator) Close() error {
	if b.iter != nil {
		return b.iter.Close()
	}
	return nil
}
