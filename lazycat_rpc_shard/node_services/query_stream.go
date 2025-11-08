package node_services

import (
	"context"
	"fmt"

	"github.com/cockroachdb/pebble"
)

// QueryStream provides streaming query results
type QueryStream struct {
	resultCh chan QueryResult
	errCh    chan error
	cancelFn context.CancelFunc
}

// QueryResult represents a single query result
type QueryResult struct {
	Key   []byte
	Value []byte
}

// NewQueryStream creates a new query stream
func NewQueryStream(bufferSize int) *QueryStream {
	if bufferSize <= 0 {
		bufferSize = 100
	}
	return &QueryStream{
		resultCh: make(chan QueryResult, bufferSize),
		errCh:    make(chan error, 1),
	}
}

// Results returns the result channel
func (s *QueryStream) Results() <-chan QueryResult {
	return s.resultCh
}

// Errors returns the error channel
func (s *QueryStream) Errors() <-chan error {
	return s.errCh
}

// Cancel cancels the stream
func (s *QueryStream) Cancel() {
	if s.cancelFn != nil {
		s.cancelFn()
	}
}

// StreamQueryByPrefix streams query results by prefix
func (s *PebbleService) StreamQueryByPrefix(ctx context.Context, prefix []byte, bufferSize int) *QueryStream {
	stream := NewQueryStream(bufferSize)

	streamCtx, cancel := context.WithCancel(ctx)
	stream.cancelFn = cancel

	go func() {
		defer close(stream.resultCh)
		defer close(stream.errCh)

		if !s.started.Load() {
			stream.errCh <- ErrServiceNotStarted
			return
		}

		if len(prefix) == 0 {
			stream.errCh <- ErrInvalidKey
			return
		}

		upperBound := prefixUpperBound(prefix)

		s.mu.RLock()
		iter, err := s.db.NewIter(&pebble.IterOptions{
			LowerBound: prefix,
			UpperBound: upperBound,
		})
		s.mu.RUnlock()

		if err != nil {
			stream.errCh <- fmt.Errorf("failed to create iterator: %w", err)
			return
		}
		defer iter.Close()

		for iter.First(); iter.Valid(); iter.Next() {
			select {
			case <-streamCtx.Done():
				stream.errCh <- streamCtx.Err()
				return
			default:
			}

			// Copy key and value to avoid iterator reuse issues
			key := make([]byte, len(iter.Key()))
			copy(key, iter.Key())

			value := make([]byte, len(iter.Value()))
			copy(value, iter.Value())

			// Decompress if needed
			decompressed, err := s.compressor.Decompress(value)
			if err != nil {
				stream.errCh <- fmt.Errorf("decompression error: %w", err)
				return
			}

			select {
			case stream.resultCh <- QueryResult{Key: key, Value: decompressed}:
			case <-streamCtx.Done():
				stream.errCh <- streamCtx.Err()
				return
			}
		}

		if err := iter.Error(); err != nil {
			stream.errCh <- fmt.Errorf("iterator error: %w", err)
		}
	}()

	return stream
}

// StreamQueryByRange streams query results within a key range
func (s *PebbleService) StreamQueryByRange(ctx context.Context, start, end []byte, bufferSize int) *QueryStream {
	stream := NewQueryStream(bufferSize)

	streamCtx, cancel := context.WithCancel(ctx)
	stream.cancelFn = cancel

	go func() {
		defer close(stream.resultCh)
		defer close(stream.errCh)

		if !s.started.Load() {
			stream.errCh <- ErrServiceNotStarted
			return
		}

		if len(start) == 0 {
			stream.errCh <- ErrInvalidKey
			return
		}

		s.mu.RLock()
		iter, err := s.db.NewIter(&pebble.IterOptions{
			LowerBound: start,
			UpperBound: end,
		})
		s.mu.RUnlock()

		if err != nil {
			stream.errCh <- fmt.Errorf("failed to create iterator: %w", err)
			return
		}
		defer iter.Close()

		for iter.First(); iter.Valid(); iter.Next() {
			select {
			case <-streamCtx.Done():
				stream.errCh <- streamCtx.Err()
				return
			default:
			}

			key := make([]byte, len(iter.Key()))
			copy(key, iter.Key())

			value := make([]byte, len(iter.Value()))
			copy(value, iter.Value())

			decompressed, err := s.compressor.Decompress(value)
			if err != nil {
				stream.errCh <- fmt.Errorf("decompression error: %w", err)
				return
			}

			select {
			case stream.resultCh <- QueryResult{Key: key, Value: decompressed}:
			case <-streamCtx.Done():
				stream.errCh <- streamCtx.Err()
				return
			}
		}

		if err := iter.Error(); err != nil {
			stream.errCh <- fmt.Errorf("iterator error: %w", err)
		}
	}()

	return stream
}

// BatchStreamQuery streams results in batches for better performance
func (s *PebbleService) BatchStreamQuery(ctx context.Context, prefix []byte, batchSize, bufferSize int) *QueryStream {
	stream := NewQueryStream(bufferSize)

	streamCtx, cancel := context.WithCancel(ctx)
	stream.cancelFn = cancel

	if batchSize <= 0 {
		batchSize = 1000
	}

	go func() {
		defer close(stream.resultCh)
		defer close(stream.errCh)

		if !s.started.Load() {
			stream.errCh <- ErrServiceNotStarted
			return
		}

		if len(prefix) == 0 {
			stream.errCh <- ErrInvalidKey
			return
		}

		upperBound := prefixUpperBound(prefix)

		s.mu.RLock()
		iter, err := s.db.NewIter(&pebble.IterOptions{
			LowerBound: prefix,
			UpperBound: upperBound,
		})
		s.mu.RUnlock()

		if err != nil {
			stream.errCh <- fmt.Errorf("failed to create iterator: %w", err)
			return
		}
		defer iter.Close()

		batchIter := NewBatchIterator(iter, batchSize)
		defer batchIter.Close()

		for {
			select {
			case <-streamCtx.Done():
				stream.errCh <- streamCtx.Err()
				return
			default:
			}

			keys, hasMore := batchIter.NextBatch()
			if len(keys) == 0 {
				break
			}

			// Process batch
			for _, key := range keys {
				// Get value from DB
				value, closer, err := s.db.Get(key)
				if err != nil {
					if err != pebble.ErrNotFound {
						stream.errCh <- fmt.Errorf("failed to get value: %w", err)
						return
					}
					continue
				}

				valueCopy := make([]byte, len(value))
				copy(valueCopy, value)
				closer.Close()

				decompressed, err := s.compressor.Decompress(valueCopy)
				if err != nil {
					stream.errCh <- fmt.Errorf("decompression error: %w", err)
					return
				}

				select {
				case stream.resultCh <- QueryResult{Key: key, Value: decompressed}:
				case <-streamCtx.Done():
					stream.errCh <- streamCtx.Err()
					return
				}
			}

			if !hasMore {
				break
			}
		}

		if err := iter.Error(); err != nil {
			stream.errCh <- fmt.Errorf("iterator error: %w", err)
		}
	}()

	return stream
}

// prefixUpperBound returns the upper bound for a prefix scan
func prefixUpperBound(prefix []byte) []byte {
	if len(prefix) == 0 {
		return nil
	}

	end := make([]byte, len(prefix))
	copy(end, prefix)

	for i := len(end) - 1; i >= 0; i-- {
		if end[i] < 0xff {
			end[i]++
			return end[:i+1]
		}
	}

	return nil
}
