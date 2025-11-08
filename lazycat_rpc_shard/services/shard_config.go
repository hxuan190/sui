package services

import (
	"sync"
	"time"
)

type ShardHealth struct {
	ShardID         uint8
	IsHealthy       bool
	FailureCount    int
	LastFailureTime time.Time
	LastSuccessTime time.Time
	mu              sync.RWMutex
}

func NewShardHealth(shardID uint8) *ShardHealth {
	return &ShardHealth{
		ShardID:         shardID,
		IsHealthy:       true,
		LastSuccessTime: time.Now(),
	}
}

func (sh *ShardHealth) MarkFailure() {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	sh.FailureCount++
	sh.LastFailureTime = time.Now()
	if sh.FailureCount >= 3 {
		sh.IsHealthy = false
	}
}

func (sh *ShardHealth) MarkSuccess() {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	sh.FailureCount = 0
	sh.LastSuccessTime = time.Now()
	sh.IsHealthy = true
}

func (sh *ShardHealth) ShouldRetry() bool {
	sh.mu.RLock()
	defer sh.mu.RUnlock()
	if sh.IsHealthy {
		return true
	}
	return time.Since(sh.LastFailureTime) > 30*time.Second
}

func (sh *ShardHealth) GetHealth() bool {
	sh.mu.RLock()
	defer sh.mu.RUnlock()
	return sh.IsHealthy
}
