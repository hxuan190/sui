package services

import (
	"sync"
	"sync/atomic"
)

type RequestDeduplicator struct {
	inflight map[string]*inflightRequest
	mu       sync.Mutex

	totalRequests       atomic.Uint64
	deduplicatedCount   atomic.Uint64
	activeInflightCount atomic.Int64
}

type inflightRequest struct {
	wg     sync.WaitGroup
	result interface{}
	err    error
	once   sync.Once
}

func NewRequestDeduplicator() *RequestDeduplicator {
	return &RequestDeduplicator{
		inflight: make(map[string]*inflightRequest),
	}
}

func (d *RequestDeduplicator) Do(key string, fn func() (interface{}, error)) (interface{}, error) {
	d.totalRequests.Add(1)

	d.mu.Lock()

	if req, ok := d.inflight[key]; ok {
		d.mu.Unlock()
		d.deduplicatedCount.Add(1)
		req.wg.Wait()
		return req.result, req.err
	}

	req := &inflightRequest{}
	req.wg.Add(1)
	d.inflight[key] = req
	d.activeInflightCount.Add(1)
	d.mu.Unlock()

	req.once.Do(func() {
		req.result, req.err = fn()
		req.wg.Done()
	})

	d.mu.Lock()
	delete(d.inflight, key)
	d.activeInflightCount.Add(-1)
	d.mu.Unlock()

	return req.result, req.err
}

func (d *RequestDeduplicator) GetStats() map[string]interface{} {
	total := d.totalRequests.Load()
	deduplicated := d.deduplicatedCount.Load()

	deduplicationRate := 0.0
	if total > 0 {
		deduplicationRate = float64(deduplicated) / float64(total)
	}

	return map[string]interface{}{
		"total_requests":     total,
		"deduplicated_count": deduplicated,
		"deduplication_rate": deduplicationRate,
		"active_inflight":    d.activeInflightCount.Load(),
		"unique_requests":    total - deduplicated,
	}
}

func (d *RequestDeduplicator) Clear() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.inflight = make(map[string]*inflightRequest)
}
