package routing

import (
	"fmt"
	"sync"
)

type PrefixRouter struct {
	shardMap   map[string]uint8
	shardCount int
	mu         sync.RWMutex
}

func NewPrefixRouter(shardCount int) *PrefixRouter {
	if shardCount <= 0 || shardCount > 256 {
		panic(fmt.Sprintf("invalid shard count: %d, must be between 1 and 256", shardCount))
	}

	router := &PrefixRouter{
		shardMap:   make(map[string]uint8, 256),
		shardCount: shardCount,
	}

	router.initialize()
	return router
}

func (r *PrefixRouter) initialize() {
	bucketsPerShard := 256 / r.shardCount
	remainder := 256 % r.shardCount

	currentShard := uint8(0)
	bucketsAssigned := 0

	for i := 0; i < 256; i++ {
		prefix := fmt.Sprintf("%02x", i)
		r.shardMap[prefix] = currentShard

		bucketsAssigned++

		extraBucket := 0
		if int(currentShard) < remainder {
			extraBucket = 1
		}

		if bucketsAssigned >= bucketsPerShard+extraBucket {
			currentShard++
			bucketsAssigned = 0
		}
	}
}

func (r *PrefixRouter) GetShard(hexPrefix string) uint8 {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if shard, exists := r.shardMap[hexPrefix]; exists {
		return shard
	}

	return 0
}

func (r *PrefixRouter) GetShards(hexPrefixes []string) []uint8 {
	r.mu.RLock()
	defer r.mu.RUnlock()

	seen := make(map[uint8]bool)
	result := make([]uint8, 0, len(hexPrefixes))

	for _, prefix := range hexPrefixes {
		if shard, exists := r.shardMap[prefix]; exists {
			if !seen[shard] {
				seen[shard] = true
				result = append(result, shard)
			}
		}
	}

	return result
}

func (r *PrefixRouter) GetPrefixesForShard(shardID uint8) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	prefixes := make([]string, 0, 256/r.shardCount+1)
	for prefix, shard := range r.shardMap {
		if shard == shardID {
			prefixes = append(prefixes, prefix)
		}
	}

	return prefixes
}

func (r *PrefixRouter) GetAllShards() []uint8 {
	shards := make([]uint8, r.shardCount)
	for i := 0; i < r.shardCount; i++ {
		shards[i] = uint8(i)
	}
	return shards
}

func (r *PrefixRouter) GetShardCount() int {
	return r.shardCount
}

func (r *PrefixRouter) GetPrefixRange(shardID uint8) (string, string, error) {
	if int(shardID) >= r.shardCount {
		return "", "", fmt.Errorf("invalid shard ID: %d, max is %d", shardID, r.shardCount-1)
	}

	prefixes := r.GetPrefixesForShard(shardID)
	if len(prefixes) == 0 {
		return "", "", fmt.Errorf("no prefixes found for shard %d", shardID)
	}

	minPrefix := prefixes[0]
	maxPrefix := prefixes[0]

	for _, prefix := range prefixes {
		if prefix < minPrefix {
			minPrefix = prefix
		}
		if prefix > maxPrefix {
			maxPrefix = prefix
		}
	}

	return minPrefix, maxPrefix, nil
}

func (r *PrefixRouter) Reconfigure(newShardCount int) error {
	if newShardCount <= 0 || newShardCount > 256 {
		return fmt.Errorf("invalid shard count: %d", newShardCount)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.shardCount = newShardCount
	r.shardMap = make(map[string]uint8, 256)
	r.initialize()

	return nil
}
