package node_services

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

type BatchItem struct {
	ObjectType string
	ObjectID   []byte
}

type IndexBatcher struct {
	indexSvc *TypeIndexService
	buffer   []BatchItem
	mu       sync.Mutex
	ticker   *time.Ticker
	stopCh   chan struct{}
	wg       sync.WaitGroup

	batchSize     int
	flushInterval time.Duration

	itemsBuffered  atomic.Uint64
	batchesFlushed atomic.Uint64
	itemsFlushed   atomic.Uint64
	flushErrors    atomic.Uint64
}

func NewIndexBatcher(indexSvc *TypeIndexService, batchSize int, flushInterval time.Duration) *IndexBatcher {
	if batchSize <= 0 {
		batchSize = 1000
	}
	if flushInterval <= 0 {
		flushInterval = 5 * time.Second
	}

	return &IndexBatcher{
		indexSvc:      indexSvc,
		buffer:        make([]BatchItem, 0, batchSize),
		batchSize:     batchSize,
		flushInterval: flushInterval,
		stopCh:        make(chan struct{}),
	}
}

func (b *IndexBatcher) Start(ctx context.Context) error {
	b.ticker = time.NewTicker(b.flushInterval)
	b.wg.Add(1)

	go func() {
		defer b.wg.Done()
		for {
			select {
			case <-ctx.Done():
				b.flush()
				return
			case <-b.stopCh:
				b.flush()
				return
			case <-b.ticker.C:
				b.flush()
			}
		}
	}()

	return nil
}

func (b *IndexBatcher) Stop() error {
	close(b.stopCh)
	if b.ticker != nil {
		b.ticker.Stop()
	}
	b.wg.Wait()
	return nil
}

func (b *IndexBatcher) Add(objectType string, objectID []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.buffer = append(b.buffer, BatchItem{
		ObjectType: objectType,
		ObjectID:   objectID,
	})
	b.itemsBuffered.Add(1)

	if len(b.buffer) >= b.batchSize {
		return b.flushLocked()
	}

	return nil
}

func (b *IndexBatcher) flush() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.flushLocked()
}

func (b *IndexBatcher) flushLocked() error {
	if len(b.buffer) == 0 {
		return nil
	}

	items := make(map[string][]byte, len(b.buffer))
	for _, item := range b.buffer {
		items[item.ObjectType] = item.ObjectID
	}

	if err := b.indexSvc.BatchIndex(items); err != nil {
		b.flushErrors.Add(1)
		return fmt.Errorf("failed to flush batch: %w", err)
	}

	b.batchesFlushed.Add(1)
	b.itemsFlushed.Add(uint64(len(b.buffer)))
	b.buffer = b.buffer[:0]

	return nil
}

func (b *IndexBatcher) GetStats() BatcherStats {
	b.mu.Lock()
	bufferSize := len(b.buffer)
	b.mu.Unlock()

	return BatcherStats{
		ItemsBuffered:  b.itemsBuffered.Load(),
		BatchesFlushed: b.batchesFlushed.Load(),
		ItemsFlushed:   b.itemsFlushed.Load(),
		FlushErrors:    b.flushErrors.Load(),
		CurrentBuffer:  uint64(bufferSize),
		BatchSize:      uint64(b.batchSize),
	}
}

type BatcherStats struct {
	ItemsBuffered  uint64
	BatchesFlushed uint64
	ItemsFlushed   uint64
	FlushErrors    uint64
	CurrentBuffer  uint64
	BatchSize      uint64
}
