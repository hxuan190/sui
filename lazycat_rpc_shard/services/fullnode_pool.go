package services

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	pb "github.com/hxuan190/guppy_rpc/proto/sui/rpc/v2"
	"github.com/rs/zerolog/log"
)

// FullnodePool manages multiple fullnode endpoints with load balancing and failover
type FullnodePool struct {
	clients        []*SuiFullnodeClient
	currentIndex   atomic.Uint32
	healthyClients atomic.Uint32
	mu             sync.RWMutex

	// Health check
	healthCheckInterval time.Duration
	stopHealthCheck     chan struct{}

	// Metrics
	requestCount  atomic.Uint64
	successCount  atomic.Uint64
	errorCount    atomic.Uint64
	failoverCount atomic.Uint64
}

// FullnodePoolConfig holds configuration for the fullnode pool
type FullnodePoolConfig struct {
	Endpoints           []string
	Timeout             time.Duration
	MaxRetries          int
	RetryBackoff        time.Duration
	MaxFailures         uint32
	ResetTimeout        time.Duration
	HealthCheckInterval time.Duration
}

// DefaultFullnodePoolConfig returns default configuration
func DefaultFullnodePoolConfig() *FullnodePoolConfig {
	return &FullnodePoolConfig{
		Endpoints: []string{
			"https://fullnode.mainnet.sui.io:443",
		},
		Timeout:             30 * time.Second,
		MaxRetries:          2, // Lower retries per endpoint since we have multiple
		RetryBackoff:        500 * time.Millisecond,
		MaxFailures:         5,
		ResetTimeout:        60 * time.Second,
		HealthCheckInterval: 30 * time.Second,
	}
}

// NewFullnodePool creates a new fullnode pool with multiple endpoints
func NewFullnodePool(config *FullnodePoolConfig) (*FullnodePool, error) {
	if config == nil {
		config = DefaultFullnodePoolConfig()
	}

	if len(config.Endpoints) == 0 {
		return nil, fmt.Errorf("at least one fullnode endpoint is required")
	}

	pool := &FullnodePool{
		clients:             make([]*SuiFullnodeClient, 0, len(config.Endpoints)),
		healthCheckInterval: config.HealthCheckInterval,
		stopHealthCheck:     make(chan struct{}),
	}

	// Create a client for each endpoint
	for _, url := range config.Endpoints {
		clientConfig := &SuiFullnodeConfig{
			URL:          url,
			Enabled:      true,
			Timeout:      config.Timeout,
			MaxRetries:   config.MaxRetries,
			RetryBackoff: config.RetryBackoff,
			MaxFailures:  config.MaxFailures,
			ResetTimeout: config.ResetTimeout,
		}

		client, err := NewSuiFullnodeClient(clientConfig)
		if err != nil {
			log.Warn().
				Err(err).
				Str("url", url).
				Msg("Failed to create fullnode client, skipping")
			continue
		}

		pool.clients = append(pool.clients, client)
	}

	if len(pool.clients) == 0 {
		return nil, fmt.Errorf("failed to create any fullnode clients")
	}

	pool.healthyClients.Store(uint32(len(pool.clients)))

	// Start health check worker
	go pool.healthCheckWorker()

	log.Info().
		Int("endpoints", len(pool.clients)).
		Dur("health_check_interval", config.HealthCheckInterval).
		Msg("FullnodePool initialized")

	return pool, nil
}

// GetTransaction retrieves a transaction using round-robin load balancing with failover
func (p *FullnodePool) GetTransaction(ctx context.Context, req *pb.GetTransactionRequest) (*pb.GetTransactionResponse, error) {
	p.requestCount.Add(1)

	if len(p.clients) == 0 {
		return nil, fmt.Errorf("no fullnode clients available")
	}

	// Try each client in round-robin order with failover
	startIndex := p.getNextClientIndex()

	for i := 0; i < len(p.clients); i++ {
		clientIndex := (startIndex + uint32(i)) % uint32(len(p.clients))
		client := p.clients[clientIndex]

		// Skip if circuit breaker is open
		if client.isCircuitOpen() {
			log.Debug().
				Str("url", client.url).
				Msg("Skipping fullnode with open circuit breaker")
			continue
		}

		resp, err := client.GetTransaction(ctx, req)
		if err == nil {
			p.successCount.Add(1)
			if i > 0 {
				p.failoverCount.Add(1)
				log.Info().
					Int("failover_attempts", i).
					Str("successful_url", client.url).
					Msg("Request succeeded after failover")
			}
			return resp, nil
		}

		log.Warn().
			Err(err).
			Str("url", client.url).
			Int("attempt", i+1).
			Msg("Fullnode request failed, trying next endpoint")
	}

	// All clients failed
	p.errorCount.Add(1)
	return nil, fmt.Errorf("all fullnode endpoints failed")
}

// BatchGetTransactions retrieves multiple transactions with load balancing
func (p *FullnodePool) BatchGetTransactions(ctx context.Context, req *pb.BatchGetTransactionsRequest) (*pb.BatchGetTransactionsResponse, error) {
	p.requestCount.Add(1)

	if len(p.clients) == 0 {
		return nil, fmt.Errorf("no fullnode clients available")
	}

	// Try each client with failover
	startIndex := p.getNextClientIndex()

	for i := 0; i < len(p.clients); i++ {
		clientIndex := (startIndex + uint32(i)) % uint32(len(p.clients))
		client := p.clients[clientIndex]

		if client.isCircuitOpen() {
			continue
		}

		resp, err := client.BatchGetTransactions(ctx, req)
		if err == nil {
			p.successCount.Add(1)
			if i > 0 {
				p.failoverCount.Add(1)
			}
			return resp, nil
		}

		log.Warn().
			Err(err).
			Str("url", client.url).
			Int("attempt", i+1).
			Msg("Batch request failed, trying next endpoint")
	}

	p.errorCount.Add(1)
	return nil, fmt.Errorf("all fullnode endpoints failed")
}

// GetCheckpoint retrieves a checkpoint with load balancing
func (p *FullnodePool) GetCheckpoint(ctx context.Context, req *pb.GetCheckpointRequest) (*pb.GetCheckpointResponse, error) {
	p.requestCount.Add(1)

	if len(p.clients) == 0 {
		return nil, fmt.Errorf("no fullnode clients available")
	}

	// Try each client with failover
	startIndex := p.getNextClientIndex()

	for i := 0; i < len(p.clients); i++ {
		clientIndex := (startIndex + uint32(i)) % uint32(len(p.clients))
		client := p.clients[clientIndex]

		if client.isCircuitOpen() {
			continue
		}

		resp, err := client.GetCheckpoint(ctx, req)
		if err == nil {
			p.successCount.Add(1)
			if i > 0 {
				p.failoverCount.Add(1)
			}
			return resp, nil
		}

		log.Warn().
			Err(err).
			Str("url", client.url).
			Int("attempt", i+1).
			Msg("GetCheckpoint failed, trying next endpoint")
	}

	p.errorCount.Add(1)
	return nil, fmt.Errorf("all fullnode endpoints failed")
}

// GetEpoch retrieves epoch information with load balancing
func (p *FullnodePool) GetEpoch(ctx context.Context, req *pb.GetEpochRequest) (*pb.GetEpochResponse, error) {
	p.requestCount.Add(1)

	if len(p.clients) == 0 {
		return nil, fmt.Errorf("no fullnode clients available")
	}

	// Try each client with failover
	startIndex := p.getNextClientIndex()

	for i := 0; i < len(p.clients); i++ {
		clientIndex := (startIndex + uint32(i)) % uint32(len(p.clients))
		client := p.clients[clientIndex]

		if client.isCircuitOpen() {
			continue
		}

		resp, err := client.GetEpoch(ctx, req)
		if err == nil {
			p.successCount.Add(1)
			if i > 0 {
				p.failoverCount.Add(1)
			}
			return resp, nil
		}

		log.Warn().
			Err(err).
			Str("url", client.url).
			Int("attempt", i+1).
			Msg("GetEpoch failed, trying next endpoint")
	}

	p.errorCount.Add(1)
	return nil, fmt.Errorf("all fullnode endpoints failed")
}

// ListOwnedObjects retrieves objects owned by an address with load balancing
func (p *FullnodePool) ListOwnedObjects(ctx context.Context, req *pb.ListOwnedObjectsRequest) (*pb.ListOwnedObjectsResponse, error) {
	p.requestCount.Add(1)

	if len(p.clients) == 0 {
		return nil, fmt.Errorf("no fullnode clients available")
	}

	// Try each client with failover
	startIndex := p.getNextClientIndex()

	for i := 0; i < len(p.clients); i++ {
		clientIndex := (startIndex + uint32(i)) % uint32(len(p.clients))
		client := p.clients[clientIndex]

		if client.isCircuitOpen() {
			continue
		}

		resp, err := client.ListOwnedObjects(ctx, req)
		if err == nil {
			p.successCount.Add(1)
			if i > 0 {
				p.failoverCount.Add(1)
			}
			return resp, nil
		}

		log.Warn().
			Err(err).
			Str("url", client.url).
			Int("attempt", i+1).
			Msg("ListOwnedObjects failed, trying next endpoint")
	}

	p.errorCount.Add(1)
	return nil, fmt.Errorf("all fullnode endpoints failed")
}

// GetBalance retrieves the balance of a specific coin type for an address with load balancing
func (p *FullnodePool) GetBalance(ctx context.Context, req *pb.GetBalanceRequest) (*pb.GetBalanceResponse, error) {
	p.requestCount.Add(1)

	if len(p.clients) == 0 {
		return nil, fmt.Errorf("no fullnode clients available")
	}

	// Try each client with failover
	startIndex := p.getNextClientIndex()

	for i := 0; i < len(p.clients); i++ {
		clientIndex := (startIndex + uint32(i)) % uint32(len(p.clients))
		client := p.clients[clientIndex]

		if client.isCircuitOpen() {
			continue
		}

		resp, err := client.GetBalance(ctx, req)
		if err == nil {
			p.successCount.Add(1)
			if i > 0 {
				p.failoverCount.Add(1)
			}
			return resp, nil
		}

		log.Warn().
			Err(err).
			Str("url", client.url).
			Int("attempt", i+1).
			Msg("GetBalance failed, trying next endpoint")
	}

	p.errorCount.Add(1)
	return nil, fmt.Errorf("all fullnode endpoints failed")
}

// ListBalances retrieves all coin balances for an address with load balancing
func (p *FullnodePool) ListBalances(ctx context.Context, req *pb.ListBalancesRequest) (*pb.ListBalancesResponse, error) {
	p.requestCount.Add(1)

	if len(p.clients) == 0 {
		return nil, fmt.Errorf("no fullnode clients available")
	}

	// Try each client with failover
	startIndex := p.getNextClientIndex()

	for i := 0; i < len(p.clients); i++ {
		clientIndex := (startIndex + uint32(i)) % uint32(len(p.clients))
		client := p.clients[clientIndex]

		if client.isCircuitOpen() {
			continue
		}

		resp, err := client.ListBalances(ctx, req)
		if err == nil {
			p.successCount.Add(1)
			if i > 0 {
				p.failoverCount.Add(1)
			}
			return resp, nil
		}

		log.Warn().
			Err(err).
			Str("url", client.url).
			Int("attempt", i+1).
			Msg("ListBalances failed, trying next endpoint")
	}

	p.errorCount.Add(1)
	return nil, fmt.Errorf("all fullnode endpoints failed")
}

// GetCoinInfo retrieves metadata about a coin type with load balancing
func (p *FullnodePool) GetCoinInfo(ctx context.Context, req *pb.GetCoinInfoRequest) (*pb.GetCoinInfoResponse, error) {
	p.requestCount.Add(1)

	if len(p.clients) == 0 {
		return nil, fmt.Errorf("no fullnode clients available")
	}

	// Try each client with failover
	startIndex := p.getNextClientIndex()

	for i := 0; i < len(p.clients); i++ {
		clientIndex := (startIndex + uint32(i)) % uint32(len(p.clients))
		client := p.clients[clientIndex]

		if client.isCircuitOpen() {
			continue
		}

		resp, err := client.GetCoinInfo(ctx, req)
		if err == nil {
			p.successCount.Add(1)
			if i > 0 {
				p.failoverCount.Add(1)
			}
			return resp, nil
		}

		log.Warn().
			Err(err).
			Str("url", client.url).
			Int("attempt", i+1).
			Msg("GetCoinInfo failed, trying next endpoint")
	}

	p.errorCount.Add(1)
	return nil, fmt.Errorf("all fullnode endpoints failed")
}

// ListDynamicFields retrieves dynamic fields for a parent object with load balancing
func (p *FullnodePool) ListDynamicFields(ctx context.Context, req *pb.ListDynamicFieldsRequest) (*pb.ListDynamicFieldsResponse, error) {
	p.requestCount.Add(1)

	if len(p.clients) == 0 {
		return nil, fmt.Errorf("no fullnode clients available")
	}

	// Try each client with failover
	startIndex := p.getNextClientIndex()

	for i := 0; i < len(p.clients); i++ {
		clientIndex := (startIndex + uint32(i)) % uint32(len(p.clients))
		client := p.clients[clientIndex]

		if client.isCircuitOpen() {
			continue
		}

		resp, err := client.ListDynamicFields(ctx, req)
		if err == nil {
			p.successCount.Add(1)
			if i > 0 {
				p.failoverCount.Add(1)
			}
			return resp, nil
		}

		log.Warn().
			Err(err).
			Str("url", client.url).
			Int("attempt", i+1).
			Msg("ListDynamicFields failed, trying next endpoint")
	}

	p.errorCount.Add(1)
	return nil, fmt.Errorf("all fullnode endpoints failed")
}

// ExecuteTransaction executes a transaction with load balancing
func (p *FullnodePool) ExecuteTransaction(ctx context.Context, req *pb.ExecuteTransactionRequest) (*pb.ExecuteTransactionResponse, error) {
	p.requestCount.Add(1)

	if len(p.clients) == 0 {
		return nil, fmt.Errorf("no fullnode clients available")
	}

	startIndex := p.getNextClientIndex()

	for i := 0; i < len(p.clients); i++ {
		clientIndex := (startIndex + uint32(i)) % uint32(len(p.clients))
		client := p.clients[clientIndex]

		if client.isCircuitOpen() {
			continue
		}

		resp, err := client.ExecuteTransaction(ctx, req)
		if err == nil {
			p.successCount.Add(1)
			if i > 0 {
				p.failoverCount.Add(1)
			}
			return resp, nil
		}

		log.Warn().
			Err(err).
			Str("url", client.url).
			Int("attempt", i+1).
			Msg("ExecuteTransaction failed, trying next endpoint")
	}

	p.errorCount.Add(1)
	return nil, fmt.Errorf("all fullnode endpoints failed")
}

// SimulateTransaction simulates a transaction with load balancing
func (p *FullnodePool) SimulateTransaction(ctx context.Context, req *pb.SimulateTransactionRequest) (*pb.SimulateTransactionResponse, error) {
	p.requestCount.Add(1)

	if len(p.clients) == 0 {
		return nil, fmt.Errorf("no fullnode clients available")
	}

	startIndex := p.getNextClientIndex()

	for i := 0; i < len(p.clients); i++ {
		clientIndex := (startIndex + uint32(i)) % uint32(len(p.clients))
		client := p.clients[clientIndex]

		if client.isCircuitOpen() {
			continue
		}

		resp, err := client.SimulateTransaction(ctx, req)
		if err == nil {
			p.successCount.Add(1)
			if i > 0 {
				p.failoverCount.Add(1)
			}
			return resp, nil
		}

		log.Warn().
			Err(err).
			Str("url", client.url).
			Int("attempt", i+1).
			Msg("SimulateTransaction failed, trying next endpoint")
	}

	p.errorCount.Add(1)
	return nil, fmt.Errorf("all fullnode endpoints failed")
}

// getNextClientIndex returns the next client index using round-robin
func (p *FullnodePool) getNextClientIndex() uint32 {
	return p.currentIndex.Add(1) % uint32(len(p.clients))
}

// healthCheckWorker periodically checks health of all endpoints
func (p *FullnodePool) healthCheckWorker() {
	ticker := time.NewTicker(p.healthCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-p.stopHealthCheck:
			return
		case <-ticker.C:
			p.performHealthChecks()
		}
	}
}

// performHealthChecks checks health of all endpoints
func (p *FullnodePool) performHealthChecks() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	healthyCount := uint32(0)

	for _, client := range p.clients {
		err := client.HealthCheck(ctx)
		if err == nil {
			healthyCount++
		} else {
			log.Debug().
				Err(err).
				Str("url", client.url).
				Msg("Health check failed")
		}
	}

	p.healthyClients.Store(healthyCount)

	log.Debug().
		Uint32("healthy", healthyCount).
		Int("total", len(p.clients)).
		Msg("Health check completed")
}

// Close closes all fullnode clients
func (p *FullnodePool) Close() error {
	close(p.stopHealthCheck)

	p.mu.Lock()
	defer p.mu.Unlock()

	var lastErr error
	for _, client := range p.clients {
		if err := client.Close(); err != nil {
			lastErr = err
		}
	}

	return lastErr
}

// GetStats returns pool statistics
func (p *FullnodePool) GetStats() map[string]interface{} {
	clientStats := make([]map[string]interface{}, len(p.clients))
	for i, client := range p.clients {
		clientStats[i] = client.GetStats()
	}

	return map[string]interface{}{
		"total_endpoints":   len(p.clients),
		"healthy_endpoints": p.healthyClients.Load(),
		"request_count":     p.requestCount.Load(),
		"success_count":     p.successCount.Load(),
		"error_count":       p.errorCount.Load(),
		"failover_count":    p.failoverCount.Load(),
		"clients":           clientStats,
	}
}
