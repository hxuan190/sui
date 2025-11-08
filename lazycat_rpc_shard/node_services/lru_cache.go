package node_services

import (
	"container/list"
	"sync"
	"sync/atomic"
)

type CacheEntry struct {
	key   string
	value []byte
	size  int
}

type LRUCache struct {
	capacity    int
	currentSize int
	items       map[string]*list.Element
	evictList   *list.List
	mu          sync.RWMutex

	hits   atomic.Uint64
	misses atomic.Uint64
	evicts atomic.Uint64
}

func NewLRUCache(capacity int) *LRUCache {
	return &LRUCache{
		capacity:  capacity,
		items:     make(map[string]*list.Element),
		evictList: list.New(),
	}
}

func (c *LRUCache) Get(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if elem, ok := c.items[key]; ok {
		c.evictList.MoveToFront(elem)
		entry := elem.Value.(*CacheEntry)
		c.hits.Add(1)
		result := make([]byte, len(entry.value))
		copy(result, entry.value)
		return result, true
	}

	c.misses.Add(1)
	return nil, false
}

func (c *LRUCache) Set(key string, value []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if elem, ok := c.items[key]; ok {
		c.evictList.MoveToFront(elem)
		entry := elem.Value.(*CacheEntry)
		c.currentSize -= entry.size
		entry.value = make([]byte, len(value))
		copy(entry.value, value)
		entry.size = len(value)
		c.currentSize += entry.size
		return
	}

	entry := &CacheEntry{
		key:   key,
		value: make([]byte, len(value)),
		size:  len(value),
	}
	copy(entry.value, value)

	elem := c.evictList.PushFront(entry)
	c.items[key] = elem
	c.currentSize += entry.size

	for c.currentSize > c.capacity && c.evictList.Len() > 0 {
		c.evictOldest()
	}
}

func (c *LRUCache) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if elem, ok := c.items[key]; ok {
		c.removeElement(elem)
	}
}

func (c *LRUCache) evictOldest() {
	elem := c.evictList.Back()
	if elem != nil {
		c.removeElement(elem)
		c.evicts.Add(1)
	}
}

func (c *LRUCache) removeElement(elem *list.Element) {
	c.evictList.Remove(elem)
	entry := elem.Value.(*CacheEntry)
	delete(c.items, entry.key)
	c.currentSize -= entry.size
}

func (c *LRUCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.items = make(map[string]*list.Element)
	c.evictList.Init()
	c.currentSize = 0
}

func (c *LRUCache) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.items)
}

func (c *LRUCache) Size() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.currentSize
}

func (c *LRUCache) GetStats() LRUCacheStats {
	return LRUCacheStats{
		Hits:     c.hits.Load(),
		Misses:   c.misses.Load(),
		Evicts:   c.evicts.Load(),
		Items:    uint64(c.Len()),
		Size:     uint64(c.Size()),
		Capacity: uint64(c.capacity),
	}
}

type LRUCacheStats struct {
	Hits     uint64
	Misses   uint64
	Evicts   uint64
	Items    uint64
	Size     uint64
	Capacity uint64
}

func (s *LRUCacheStats) HitRate() float64 {
	total := s.Hits + s.Misses
	if total == 0 {
		return 0
	}
	return float64(s.Hits) / float64(total)
}
