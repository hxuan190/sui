package services

import (
	"container/list"
	"sync"
)

// RoutingCache provides an LRU cache for object ID to shard ID routing
type RoutingCache struct {
	capacity  int
	cache     map[string]*list.Element
	evictList *list.List
	mu        sync.RWMutex
}

type routingEntry struct {
	key     string
	shardID uint8
}

// NewRoutingCache creates a new routing cache with the specified capacity
func NewRoutingCache(capacity int) *RoutingCache {
	return &RoutingCache{
		capacity:  capacity,
		cache:     make(map[string]*list.Element, capacity),
		evictList: list.New(),
	}
}

// Get retrieves the shard ID for an object ID
func (rc *RoutingCache) Get(objectID string) (uint8, bool) {
	rc.mu.Lock()
	defer rc.mu.Unlock()

	if elem, ok := rc.cache[objectID]; ok {
		// Move to front (most recently used)
		rc.evictList.MoveToFront(elem)
		entry := elem.Value.(*routingEntry)
		return entry.shardID, true
	}

	return 0, false
}

// Set stores the shard ID for an object ID
func (rc *RoutingCache) Set(objectID string, shardID uint8) {
	rc.mu.Lock()
	defer rc.mu.Unlock()

	// Check if already exists
	if elem, ok := rc.cache[objectID]; ok {
		// Update and move to front
		rc.evictList.MoveToFront(elem)
		entry := elem.Value.(*routingEntry)
		entry.shardID = shardID
		return
	}

	// Add new entry
	entry := &routingEntry{
		key:     objectID,
		shardID: shardID,
	}
	elem := rc.evictList.PushFront(entry)
	rc.cache[objectID] = elem

	// Evict oldest if over capacity
	if rc.evictList.Len() > rc.capacity {
		rc.evictOldest()
	}
}

// evictOldest removes the least recently used entry
func (rc *RoutingCache) evictOldest() {
	elem := rc.evictList.Back()
	if elem != nil {
		rc.evictList.Remove(elem)
		entry := elem.Value.(*routingEntry)
		delete(rc.cache, entry.key)
	}
}

// Clear removes all entries from the cache
func (rc *RoutingCache) Clear() {
	rc.mu.Lock()
	defer rc.mu.Unlock()

	rc.cache = make(map[string]*list.Element, rc.capacity)
	rc.evictList.Init()
}

// Len returns the number of entries in the cache
func (rc *RoutingCache) Len() int {
	rc.mu.RLock()
	defer rc.mu.RUnlock()
	return len(rc.cache)
}

// Stats returns cache statistics
func (rc *RoutingCache) Stats() map[string]interface{} {
	rc.mu.RLock()
	defer rc.mu.RUnlock()

	return map[string]interface{}{
		"capacity": rc.capacity,
		"size":     len(rc.cache),
	}
}
