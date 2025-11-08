package services

import (
	"crypto/sha256"
	"encoding/binary"
	"math"
	"sync"
	"sync/atomic"
)

// BloomFilter provides probabilistic membership testing for transaction digests
// Used to quickly check if a transaction might be in the cache (no false negatives)
type BloomFilter struct {
	bits      []uint64
	size      uint64
	hashCount uint32
	mu        sync.RWMutex

	// Metrics
	addCount  atomic.Uint64
	testCount atomic.Uint64
	hitCount  atomic.Uint64
}

// BloomFilterConfig holds configuration for bloom filter
type BloomFilterConfig struct {
	ExpectedElements  uint64  // Expected number of elements
	FalsePositiveRate float64 // Desired false positive rate (e.g., 0.01 for 1%)
}

// DefaultBloomFilterConfig returns default configuration
func DefaultBloomFilterConfig() *BloomFilterConfig {
	return &BloomFilterConfig{
		ExpectedElements:  1000000, // 1M transactions
		FalsePositiveRate: 0.01,    // 1% false positive rate
	}
}

// NewBloomFilter creates a new bloom filter with optimal parameters
func NewBloomFilter(config *BloomFilterConfig) *BloomFilter {
	if config == nil {
		config = DefaultBloomFilterConfig()
	}

	// Calculate optimal size and hash count
	// m = -(n * ln(p)) / (ln(2)^2)
	// k = (m/n) * ln(2)

	n := float64(config.ExpectedElements)
	p := config.FalsePositiveRate

	m := uint64(math.Ceil(-n * math.Log(p) / (math.Ln2 * math.Ln2)))
	k := uint32(math.Ceil((float64(m) / n) * math.Ln2))

	// Ensure reasonable bounds
	if k < 1 {
		k = 1
	}
	if k > 10 {
		k = 10
	}

	// Round up to multiple of 64 for efficient bit operations
	m = ((m + 63) / 64) * 64

	return &BloomFilter{
		bits:      make([]uint64, m/64),
		size:      m,
		hashCount: k,
	}
}

// Add adds a transaction digest to the bloom filter
func (bf *BloomFilter) Add(digest string) {
	bf.mu.Lock()
	defer bf.mu.Unlock()

	bf.addCount.Add(1)

	h1, h2 := bf.hash([]byte(digest))

	for i := uint32(0); i < bf.hashCount; i++ {
		// Double hashing: h(i) = h1 + i*h2
		pos := (h1 + uint64(i)*h2) % bf.size
		wordIdx := pos / 64
		bitIdx := pos % 64
		bf.bits[wordIdx] |= (1 << bitIdx)
	}
}

// Test checks if a digest might be in the filter
// Returns true if possibly present (may be false positive)
// Returns false if definitely not present (no false negatives)
func (bf *BloomFilter) Test(digest string) bool {
	bf.mu.RLock()
	defer bf.mu.RUnlock()

	bf.testCount.Add(1)

	h1, h2 := bf.hash([]byte(digest))

	for i := uint32(0); i < bf.hashCount; i++ {
		pos := (h1 + uint64(i)*h2) % bf.size
		wordIdx := pos / 64
		bitIdx := pos % 64

		if (bf.bits[wordIdx] & (1 << bitIdx)) == 0 {
			// Definitely not in the set
			return false
		}
	}

	// Possibly in the set
	bf.hitCount.Add(1)
	return true
}

// TestAndAdd tests if digest is present and adds it if not
// Returns true if digest was already present (or false positive)
func (bf *BloomFilter) TestAndAdd(digest string) bool {
	bf.mu.Lock()
	defer bf.mu.Unlock()

	bf.testCount.Add(1)
	bf.addCount.Add(1)

	h1, h2 := bf.hash([]byte(digest))
	present := true

	for i := uint32(0); i < bf.hashCount; i++ {
		pos := (h1 + uint64(i)*h2) % bf.size
		wordIdx := pos / 64
		bitIdx := pos % 64

		if (bf.bits[wordIdx] & (1 << bitIdx)) == 0 {
			present = false
		}

		bf.bits[wordIdx] |= (1 << bitIdx)
	}

	if present {
		bf.hitCount.Add(1)
	}

	return present
}

// Clear resets the bloom filter
func (bf *BloomFilter) Clear() {
	bf.mu.Lock()
	defer bf.mu.Unlock()

	for i := range bf.bits {
		bf.bits[i] = 0
	}

	bf.addCount.Store(0)
	bf.testCount.Store(0)
	bf.hitCount.Store(0)
}

// hash generates two hash values using SHA256
func (bf *BloomFilter) hash(data []byte) (uint64, uint64) {
	hash := sha256.Sum256(data)

	h1 := binary.LittleEndian.Uint64(hash[0:8])
	h2 := binary.LittleEndian.Uint64(hash[8:16])

	// Ensure h2 is odd for better distribution
	if h2%2 == 0 {
		h2++
	}

	return h1, h2
}

// GetStats returns bloom filter statistics
func (bf *BloomFilter) GetStats() map[string]interface{} {
	bf.mu.RLock()
	defer bf.mu.RUnlock()

	// Calculate estimated fill ratio
	setBits := uint64(0)
	for _, word := range bf.bits {
		setBits += uint64(popcount(word))
	}

	fillRatio := float64(setBits) / float64(bf.size)

	// Estimate false positive rate based on fill ratio
	// p ≈ (1 - e^(-kn/m))^k
	estimatedFPR := math.Pow(fillRatio, float64(bf.hashCount))

	addCount := bf.addCount.Load()
	testCount := bf.testCount.Load()
	hitCount := bf.hitCount.Load()

	hitRate := 0.0
	if testCount > 0 {
		hitRate = float64(hitCount) / float64(testCount)
	}

	return map[string]interface{}{
		"size":          bf.size,
		"hash_count":    bf.hashCount,
		"set_bits":      setBits,
		"fill_ratio":    fillRatio,
		"estimated_fpr": estimatedFPR,
		"add_count":     addCount,
		"test_count":    testCount,
		"hit_count":     hitCount,
		"hit_rate":      hitRate,
		"memory_bytes":  len(bf.bits) * 8,
	}
}

// popcount counts the number of set bits in a uint64
func popcount(x uint64) int {
	count := 0
	for x != 0 {
		count++
		x &= x - 1 // Clear lowest set bit
	}
	return count
}

// GetSize returns the size of the bloom filter in bits
func (bf *BloomFilter) GetSize() uint64 {
	return bf.size
}

// GetHashCount returns the number of hash functions used
func (bf *BloomFilter) GetHashCount() uint32 {
	return bf.hashCount
}

// GetFillRatio returns the ratio of set bits
func (bf *BloomFilter) GetFillRatio() float64 {
	bf.mu.RLock()
	defer bf.mu.RUnlock()

	setBits := uint64(0)
	for _, word := range bf.bits {
		setBits += uint64(popcount(word))
	}

	return float64(setBits) / float64(bf.size)
}
