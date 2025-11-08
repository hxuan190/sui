package services

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	pb "github.com/hxuan190/guppy_rpc/proto/sui/rpc/v2"
	"github.com/rs/zerolog/log"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
)

// SuiFullnodeClient provides a gRPC client to Sui fullnode for transaction fallback queries
type SuiFullnodeClient struct {
	conn         *grpc.ClientConn
	ledgerClient pb.LedgerServiceClient
	stateClient  pb.StateServiceClient
	url          string
	enabled      bool
	timeout      time.Duration
	maxRetries   int
	retryBackoff time.Duration
	mu           sync.RWMutex

	// Circuit breaker state
	failureCount atomic.Uint32
	maxFailures  uint32
	resetTimeout time.Duration
	lastFailure  time.Time
	circuitOpen  atomic.Bool

	// Metrics
	requestCount atomic.Uint64
	successCount atomic.Uint64
	errorCount   atomic.Uint64
}

// SuiFullnodeConfig holds configuration for the fullnode client
type SuiFullnodeConfig struct {
	URL          string
	Enabled      bool
	Timeout      time.Duration
	MaxRetries   int
	RetryBackoff time.Duration
	MaxFailures  uint32        // Circuit breaker threshold
	ResetTimeout time.Duration // Circuit breaker reset timeout
}

// DefaultFullnodeConfig returns default configuration
func DefaultFullnodeConfig() *SuiFullnodeConfig {
	return &SuiFullnodeConfig{
		URL:          "https://fullnode.mainnet.sui.io:443",
		Enabled:      true,
		Timeout:      30 * time.Second,
		MaxRetries:   3,
		RetryBackoff: 500 * time.Millisecond,
		MaxFailures:  10,
		ResetTimeout: 60 * time.Second,
	}
}

// NewSuiFullnodeClient creates a new Sui fullnode client
func NewSuiFullnodeClient(config *SuiFullnodeConfig) (*SuiFullnodeClient, error) {
	if config == nil {
		config = DefaultFullnodeConfig()
	}

	if !config.Enabled {
		log.Info().Msg("SuiFullnodeClient disabled, transaction fallback unavailable")
		return &SuiFullnodeClient{
			enabled: false,
		}, nil
	}

	if config.URL == "" {
		return nil, fmt.Errorf("fullnode URL is required")
	}

	client := &SuiFullnodeClient{
		url:          config.URL,
		enabled:      config.Enabled,
		timeout:      config.Timeout,
		maxRetries:   config.MaxRetries,
		retryBackoff: config.RetryBackoff,
		maxFailures:  config.MaxFailures,
		resetTimeout: config.ResetTimeout,
	}

	// Establish connection
	if err := client.connect(); err != nil {
		return nil, fmt.Errorf("failed to connect to fullnode: %w", err)
	}

	log.Info().
		Str("url", config.URL).
		Dur("timeout", config.Timeout).
		Int("max_retries", config.MaxRetries).
		Msg("SuiFullnodeClient initialized")

	return client, nil
}

// connect establishes a gRPC connection to the fullnode
func (c *SuiFullnodeClient) connect() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Close existing connection if any
	if c.conn != nil {
		c.conn.Close()
	}

	// Create gRPC connection with keepalive
	dialOpts := []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:                30 * time.Second,
			Timeout:             10 * time.Second,
			PermitWithoutStream: true,
		}),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(50*1024*1024), // 50MB max message size
			grpc.MaxCallSendMsgSize(10*1024*1024), // 10MB max send size
		),
	}

	conn, err := grpc.NewClient(c.url, dialOpts...)
	if err != nil {
		return fmt.Errorf("failed to create gRPC client: %w", err)
	}

	c.conn = conn
	c.ledgerClient = pb.NewLedgerServiceClient(conn)
	c.stateClient = pb.NewStateServiceClient(conn)

	log.Debug().Str("url", c.url).Msg("Connected to Sui fullnode")
	return nil
}

// GetTransaction retrieves a transaction from the fullnode
func (c *SuiFullnodeClient) GetTransaction(ctx context.Context, req *pb.GetTransactionRequest) (*pb.GetTransactionResponse, error) {
	if !c.enabled {
		return nil, fmt.Errorf("fullnode client is disabled")
	}

	// Check circuit breaker
	if c.isCircuitOpen() {
		return nil, fmt.Errorf("circuit breaker is open, fullnode unavailable")
	}

	c.requestCount.Add(1)

	// Create context with timeout
	timeoutCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	var resp *pb.GetTransactionResponse
	var err error

	// Retry logic with exponential backoff
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff
			backoff := c.retryBackoff * time.Duration(1<<uint(attempt-1))
			select {
			case <-timeoutCtx.Done():
				return nil, timeoutCtx.Err()
			case <-time.After(backoff):
			}

			log.Debug().
				Int("attempt", attempt).
				Dur("backoff", backoff).
				Msg("Retrying GetTransaction")
		}

		resp, err = c.ledgerClient.GetTransaction(timeoutCtx, req)
		if err == nil {
			c.recordSuccess()
			c.successCount.Add(1)

			log.Debug().
				Str("digest", string(req.GetDigest())).
				Int("attempts", attempt+1).
				Msg("GetTransaction succeeded")

			return resp, nil
		}

		log.Warn().
			Err(err).
			Int("attempt", attempt+1).
			Str("digest", string(req.GetDigest())).
			Msg("GetTransaction attempt failed")
	}

	// All retries exhausted
	c.recordFailure()
	c.errorCount.Add(1)

	log.Error().
		Err(err).
		Str("digest", string(req.GetDigest())).
		Int("retries", c.maxRetries).
		Msg("GetTransaction failed after all retries")

	return nil, fmt.Errorf("failed after %d retries: %w", c.maxRetries, err)
}

// BatchGetTransactions retrieves multiple transactions from the fullnode
func (c *SuiFullnodeClient) BatchGetTransactions(ctx context.Context, req *pb.BatchGetTransactionsRequest) (*pb.BatchGetTransactionsResponse, error) {
	if !c.enabled {
		return nil, fmt.Errorf("fullnode client is disabled")
	}

	// Check circuit breaker
	if c.isCircuitOpen() {
		return nil, fmt.Errorf("circuit breaker is open, fullnode unavailable")
	}

	c.requestCount.Add(1)

	// Create context with timeout
	timeoutCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	var resp *pb.BatchGetTransactionsResponse
	var err error

	// Retry logic
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			backoff := c.retryBackoff * time.Duration(1<<uint(attempt-1))
			select {
			case <-timeoutCtx.Done():
				return nil, timeoutCtx.Err()
			case <-time.After(backoff):
			}

			log.Debug().
				Int("attempt", attempt).
				Dur("backoff", backoff).
				Msg("Retrying BatchGetTransactions")
		}

		resp, err = c.ledgerClient.BatchGetTransactions(timeoutCtx, req)
		if err == nil {
			c.recordSuccess()
			c.successCount.Add(1)

			log.Debug().
				Int("count", len(req.GetDigests())).
				Int("attempts", attempt+1).
				Msg("BatchGetTransactions succeeded")

			return resp, nil
		}

		log.Warn().
			Err(err).
			Int("attempt", attempt+1).
			Int("count", len(req.GetDigests())).
			Msg("BatchGetTransactions attempt failed")
	}

	// All retries exhausted
	c.recordFailure()
	c.errorCount.Add(1)

	log.Error().
		Err(err).
		Int("count", len(req.GetDigests())).
		Int("retries", c.maxRetries).
		Msg("BatchGetTransactions failed after all retries")

	return nil, fmt.Errorf("failed after %d retries: %w", c.maxRetries, err)
}

// GetCheckpoint retrieves a checkpoint from the fullnode
func (c *SuiFullnodeClient) GetCheckpoint(ctx context.Context, req *pb.GetCheckpointRequest) (*pb.GetCheckpointResponse, error) {
	if !c.enabled {
		return nil, fmt.Errorf("fullnode client is disabled")
	}

	// Check circuit breaker
	if c.isCircuitOpen() {
		return nil, fmt.Errorf("circuit breaker is open, fullnode unavailable")
	}

	c.requestCount.Add(1)

	// Create context with timeout
	timeoutCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	var resp *pb.GetCheckpointResponse
	var err error

	// Retry logic with exponential backoff
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff
			backoff := c.retryBackoff * time.Duration(1<<uint(attempt-1))
			select {
			case <-timeoutCtx.Done():
				return nil, timeoutCtx.Err()
			case <-time.After(backoff):
			}

			log.Debug().
				Int("attempt", attempt).
				Dur("backoff", backoff).
				Msg("Retrying GetCheckpoint")
		}

		resp, err = c.ledgerClient.GetCheckpoint(timeoutCtx, req)
		if err == nil {
			c.recordSuccess()
			c.successCount.Add(1)

			log.Debug().
				Interface("checkpoint_id", req.GetCheckpointId()).
				Int("attempts", attempt+1).
				Msg("GetCheckpoint succeeded")

			return resp, nil
		}

		log.Warn().
			Err(err).
			Int("attempt", attempt+1).
			Interface("checkpoint_id", req.GetCheckpointId()).
			Msg("GetCheckpoint attempt failed")
	}

	// All retries exhausted
	c.recordFailure()
	c.errorCount.Add(1)

	log.Error().
		Err(err).
		Interface("checkpoint_id", req.GetCheckpointId()).
		Int("retries", c.maxRetries).
		Msg("GetCheckpoint failed after all retries")

	return nil, fmt.Errorf("failed after %d retries: %w", c.maxRetries, err)
}

// GetEpoch retrieves epoch information from the fullnode
func (c *SuiFullnodeClient) GetEpoch(ctx context.Context, req *pb.GetEpochRequest) (*pb.GetEpochResponse, error) {
	if !c.enabled {
		return nil, fmt.Errorf("fullnode client is disabled")
	}

	// Check circuit breaker
	if c.isCircuitOpen() {
		return nil, fmt.Errorf("circuit breaker is open, fullnode unavailable")
	}

	c.requestCount.Add(1)

	// Create context with timeout
	timeoutCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	var resp *pb.GetEpochResponse
	var err error

	// Retry logic with exponential backoff
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff
			backoff := c.retryBackoff * time.Duration(1<<uint(attempt-1))
			select {
			case <-timeoutCtx.Done():
				return nil, timeoutCtx.Err()
			case <-time.After(backoff):
			}

			log.Debug().
				Int("attempt", attempt).
				Dur("backoff", backoff).
				Msg("Retrying GetEpoch")
		}

		resp, err = c.ledgerClient.GetEpoch(timeoutCtx, req)
		if err == nil {
			c.recordSuccess()
			c.successCount.Add(1)

			log.Debug().
				Interface("epoch", req.GetEpoch()).
				Int("attempts", attempt+1).
				Msg("GetEpoch succeeded")

			return resp, nil
		}

		log.Warn().
			Err(err).
			Int("attempt", attempt+1).
			Interface("epoch", req.GetEpoch()).
			Msg("GetEpoch attempt failed")
	}

	// All retries exhausted
	c.recordFailure()
	c.errorCount.Add(1)

	log.Error().
		Err(err).
		Interface("epoch", req.GetEpoch()).
		Int("retries", c.maxRetries).
		Msg("GetEpoch failed after all retries")

	return nil, fmt.Errorf("failed after %d retries: %w", c.maxRetries, err)
}

// ListOwnedObjects retrieves objects owned by an address from the fullnode
func (c *SuiFullnodeClient) ListOwnedObjects(ctx context.Context, req *pb.ListOwnedObjectsRequest) (*pb.ListOwnedObjectsResponse, error) {
	if !c.enabled {
		return nil, fmt.Errorf("fullnode client is disabled")
	}

	// Check circuit breaker
	if c.isCircuitOpen() {
		return nil, fmt.Errorf("circuit breaker is open, fullnode unavailable")
	}

	c.requestCount.Add(1)

	// Create context with timeout
	timeoutCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	var resp *pb.ListOwnedObjectsResponse
	var err error

	// Retry logic with exponential backoff
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff
			backoff := c.retryBackoff * time.Duration(1<<uint(attempt-1))
			select {
			case <-timeoutCtx.Done():
				return nil, timeoutCtx.Err()
			case <-time.After(backoff):
			}

			log.Debug().
				Int("attempt", attempt).
				Dur("backoff", backoff).
				Msg("Retrying ListOwnedObjects")
		}

		resp, err = c.stateClient.ListOwnedObjects(timeoutCtx, req)
		if err == nil {
			c.recordSuccess()
			c.successCount.Add(1)

			log.Debug().
				Str("owner", req.GetOwner()).
				Int("objects_count", len(resp.GetObjects())).
				Int("attempts", attempt+1).
				Msg("ListOwnedObjects succeeded")

			return resp, nil
		}

		log.Warn().
			Err(err).
			Int("attempt", attempt+1).
			Str("owner", req.GetOwner()).
			Msg("ListOwnedObjects attempt failed")
	}

	// All retries exhausted
	c.recordFailure()
	c.errorCount.Add(1)

	log.Error().
		Err(err).
		Str("owner", req.GetOwner()).
		Int("retries", c.maxRetries).
		Msg("ListOwnedObjects failed after all retries")

	return nil, fmt.Errorf("failed after %d retries: %w", c.maxRetries, err)
}

// GetBalance retrieves the balance of a specific coin type for an address
func (c *SuiFullnodeClient) GetBalance(ctx context.Context, req *pb.GetBalanceRequest) (*pb.GetBalanceResponse, error) {
	if !c.enabled {
		return nil, fmt.Errorf("fullnode client is disabled")
	}

	// Check circuit breaker
	if c.isCircuitOpen() {
		return nil, fmt.Errorf("circuit breaker is open, fullnode unavailable")
	}

	c.requestCount.Add(1)

	// Create context with timeout
	timeoutCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	var resp *pb.GetBalanceResponse
	var err error

	// Retry logic with exponential backoff
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff
			backoff := c.retryBackoff * time.Duration(1<<uint(attempt-1))
			select {
			case <-timeoutCtx.Done():
				return nil, timeoutCtx.Err()
			case <-time.After(backoff):
			}

			log.Debug().
				Int("attempt", attempt).
				Dur("backoff", backoff).
				Msg("Retrying GetBalance")
		}

		resp, err = c.stateClient.GetBalance(timeoutCtx, req)
		if err == nil {
			c.recordSuccess()
			c.successCount.Add(1)

			log.Debug().
				Str("owner", req.GetOwner()).
				Str("coin_type", req.GetCoinType()).
				Int("attempts", attempt+1).
				Msg("GetBalance succeeded")

			return resp, nil
		}

		log.Warn().
			Err(err).
			Int("attempt", attempt+1).
			Str("owner", req.GetOwner()).
			Str("coin_type", req.GetCoinType()).
			Msg("GetBalance attempt failed")
	}

	// All retries exhausted
	c.recordFailure()
	c.errorCount.Add(1)

	log.Error().
		Err(err).
		Str("owner", req.GetOwner()).
		Str("coin_type", req.GetCoinType()).
		Int("retries", c.maxRetries).
		Msg("GetBalance failed after all retries")

	return nil, fmt.Errorf("failed after %d retries: %w", c.maxRetries, err)
}

// ListBalances retrieves all coin balances for an address
func (c *SuiFullnodeClient) ListBalances(ctx context.Context, req *pb.ListBalancesRequest) (*pb.ListBalancesResponse, error) {
	if !c.enabled {
		return nil, fmt.Errorf("fullnode client is disabled")
	}

	// Check circuit breaker
	if c.isCircuitOpen() {
		return nil, fmt.Errorf("circuit breaker is open, fullnode unavailable")
	}

	c.requestCount.Add(1)

	// Create context with timeout
	timeoutCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	var resp *pb.ListBalancesResponse
	var err error

	// Retry logic with exponential backoff
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff
			backoff := c.retryBackoff * time.Duration(1<<uint(attempt-1))
			select {
			case <-timeoutCtx.Done():
				return nil, timeoutCtx.Err()
			case <-time.After(backoff):
			}

			log.Debug().
				Int("attempt", attempt).
				Dur("backoff", backoff).
				Msg("Retrying ListBalances")
		}

		resp, err = c.stateClient.ListBalances(timeoutCtx, req)
		if err == nil {
			c.recordSuccess()
			c.successCount.Add(1)

			log.Debug().
				Str("owner", req.GetOwner()).
				Int("balances_count", len(resp.GetBalances())).
				Int("attempts", attempt+1).
				Msg("ListBalances succeeded")

			return resp, nil
		}

		log.Warn().
			Err(err).
			Int("attempt", attempt+1).
			Str("owner", req.GetOwner()).
			Msg("ListBalances attempt failed")
	}

	// All retries exhausted
	c.recordFailure()
	c.errorCount.Add(1)

	log.Error().
		Err(err).
		Str("owner", req.GetOwner()).
		Int("retries", c.maxRetries).
		Msg("ListBalances failed after all retries")

	return nil, fmt.Errorf("failed after %d retries: %w", c.maxRetries, err)
}

// GetCoinInfo retrieves metadata about a coin type
func (c *SuiFullnodeClient) GetCoinInfo(ctx context.Context, req *pb.GetCoinInfoRequest) (*pb.GetCoinInfoResponse, error) {
	if !c.enabled {
		return nil, fmt.Errorf("fullnode client is disabled")
	}

	// Check circuit breaker
	if c.isCircuitOpen() {
		return nil, fmt.Errorf("circuit breaker is open, fullnode unavailable")
	}

	c.requestCount.Add(1)

	// Create context with timeout
	timeoutCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	var resp *pb.GetCoinInfoResponse
	var err error

	// Retry logic with exponential backoff
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff
			backoff := c.retryBackoff * time.Duration(1<<uint(attempt-1))
			select {
			case <-timeoutCtx.Done():
				return nil, timeoutCtx.Err()
			case <-time.After(backoff):
			}

			log.Debug().
				Int("attempt", attempt).
				Dur("backoff", backoff).
				Msg("Retrying GetCoinInfo")
		}

		resp, err = c.stateClient.GetCoinInfo(timeoutCtx, req)
		if err == nil {
			c.recordSuccess()
			c.successCount.Add(1)

			log.Debug().
				Str("coin_type", req.GetCoinType()).
				Int("attempts", attempt+1).
				Msg("GetCoinInfo succeeded")

			return resp, nil
		}

		log.Warn().
			Err(err).
			Int("attempt", attempt+1).
			Str("coin_type", req.GetCoinType()).
			Msg("GetCoinInfo attempt failed")
	}

	// All retries exhausted
	c.recordFailure()
	c.errorCount.Add(1)

	log.Error().
		Err(err).
		Str("coin_type", req.GetCoinType()).
		Int("retries", c.maxRetries).
		Msg("GetCoinInfo failed after all retries")

	return nil, fmt.Errorf("failed after %d retries: %w", c.maxRetries, err)
}

// ListDynamicFields retrieves dynamic fields for a parent object
func (c *SuiFullnodeClient) ListDynamicFields(ctx context.Context, req *pb.ListDynamicFieldsRequest) (*pb.ListDynamicFieldsResponse, error) {
	if !c.enabled {
		return nil, fmt.Errorf("fullnode client is disabled")
	}

	// Check circuit breaker
	if c.isCircuitOpen() {
		return nil, fmt.Errorf("circuit breaker is open, fullnode unavailable")
	}

	c.requestCount.Add(1)

	// Create context with timeout
	timeoutCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	var resp *pb.ListDynamicFieldsResponse
	var err error

	// Retry logic with exponential backoff
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff
			backoff := c.retryBackoff * time.Duration(1<<uint(attempt-1))
			select {
			case <-timeoutCtx.Done():
				return nil, timeoutCtx.Err()
			case <-time.After(backoff):
			}

			log.Debug().
				Int("attempt", attempt).
				Dur("backoff", backoff).
				Msg("Retrying ListDynamicFields")
		}

		resp, err = c.stateClient.ListDynamicFields(timeoutCtx, req)
		if err == nil {
			c.recordSuccess()
			c.successCount.Add(1)

			log.Debug().
				Str("parent", req.GetParent()).
				Int("fields_count", len(resp.GetDynamicFields())).
				Int("attempts", attempt+1).
				Msg("ListDynamicFields succeeded")

			return resp, nil
		}

		log.Warn().
			Err(err).
			Int("attempt", attempt+1).
			Str("parent", req.GetParent()).
			Msg("ListDynamicFields attempt failed")
	}

	// All retries exhausted
	c.recordFailure()
	c.errorCount.Add(1)

	log.Error().
		Err(err).
		Str("parent", req.GetParent()).
		Int("retries", c.maxRetries).
		Msg("ListDynamicFields failed after all retries")

	return nil, fmt.Errorf("failed after %d retries: %w", c.maxRetries, err)
}

// ExecuteTransaction executes a transaction on the fullnode
func (c *SuiFullnodeClient) ExecuteTransaction(ctx context.Context, req *pb.ExecuteTransactionRequest) (*pb.ExecuteTransactionResponse, error) {
	if !c.enabled {
		return nil, fmt.Errorf("fullnode client is disabled")
	}

	if c.isCircuitOpen() {
		return nil, fmt.Errorf("circuit breaker is open, fullnode unavailable")
	}

	c.requestCount.Add(1)

	timeoutCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	var resp *pb.ExecuteTransactionResponse
	var err error

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			backoff := c.retryBackoff * time.Duration(1<<uint(attempt-1))
			select {
			case <-timeoutCtx.Done():
				return nil, timeoutCtx.Err()
			case <-time.After(backoff):
			}

			log.Debug().
				Int("attempt", attempt).
				Dur("backoff", backoff).
				Msg("Retrying ExecuteTransaction")
		}

		txExecClient := pb.NewTransactionExecutionServiceClient(c.conn)
		resp, err = txExecClient.ExecuteTransaction(timeoutCtx, req)
		if err == nil {
			c.recordSuccess()
			c.successCount.Add(1)

			log.Debug().
				Int("attempts", attempt+1).
				Msg("ExecuteTransaction succeeded")

			return resp, nil
		}

		log.Warn().
			Err(err).
			Int("attempt", attempt+1).
			Msg("ExecuteTransaction attempt failed")
	}

	c.recordFailure()
	c.errorCount.Add(1)

	log.Error().
		Err(err).
		Int("retries", c.maxRetries).
		Msg("ExecuteTransaction failed after all retries")

	return nil, fmt.Errorf("failed after %d retries: %w", c.maxRetries, err)
}

// SimulateTransaction simulates a transaction on the fullnode
func (c *SuiFullnodeClient) SimulateTransaction(ctx context.Context, req *pb.SimulateTransactionRequest) (*pb.SimulateTransactionResponse, error) {
	if !c.enabled {
		return nil, fmt.Errorf("fullnode client is disabled")
	}

	if c.isCircuitOpen() {
		return nil, fmt.Errorf("circuit breaker is open, fullnode unavailable")
	}

	c.requestCount.Add(1)

	timeoutCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	var resp *pb.SimulateTransactionResponse
	var err error

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			backoff := c.retryBackoff * time.Duration(1<<uint(attempt-1))
			select {
			case <-timeoutCtx.Done():
				return nil, timeoutCtx.Err()
			case <-time.After(backoff):
			}

			log.Debug().
				Int("attempt", attempt).
				Dur("backoff", backoff).
				Msg("Retrying SimulateTransaction")
		}

		txExecClient := pb.NewTransactionExecutionServiceClient(c.conn)
		resp, err = txExecClient.SimulateTransaction(timeoutCtx, req)
		if err == nil {
			c.recordSuccess()
			c.successCount.Add(1)

			log.Debug().
				Int("attempts", attempt+1).
				Msg("SimulateTransaction succeeded")

			return resp, nil
		}

		log.Warn().
			Err(err).
			Int("attempt", attempt+1).
			Msg("SimulateTransaction attempt failed")
	}

	c.recordFailure()
	c.errorCount.Add(1)

	log.Error().
		Err(err).
		Int("retries", c.maxRetries).
		Msg("SimulateTransaction failed after all retries")

	return nil, fmt.Errorf("failed after %d retries: %w", c.maxRetries, err)
}

// HealthCheck performs a health check on the fullnode connection
func (c *SuiFullnodeClient) HealthCheck(ctx context.Context) error {
	if !c.enabled {
		return fmt.Errorf("fullnode client is disabled")
	}

	c.mu.RLock()
	conn := c.conn
	c.mu.RUnlock()

	if conn == nil {
		return fmt.Errorf("no connection established")
	}

	// Check connection state
	state := conn.GetState()
	if state != connectivity.Ready && state != connectivity.Idle {
		log.Warn().
			Str("state", state.String()).
			Msg("Fullnode connection not ready")

		// Try to reconnect
		if err := c.connect(); err != nil {
			return fmt.Errorf("failed to reconnect: %w", err)
		}
	}

	// Try a simple GetServiceInfo call
	timeoutCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	_, err := c.ledgerClient.GetServiceInfo(timeoutCtx, &pb.GetServiceInfoRequest{})
	if err != nil {
		return fmt.Errorf("health check failed: %w", err)
	}

	return nil
}

// Close closes the fullnode connection
func (c *SuiFullnodeClient) Close() error {
	if !c.enabled {
		return nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn != nil {
		err := c.conn.Close()
		c.conn = nil
		c.ledgerClient = nil
		return err
	}

	return nil
}

// GetStats returns client statistics
func (c *SuiFullnodeClient) GetStats() map[string]interface{} {
	return map[string]interface{}{
		"enabled":          c.enabled,
		"url":              c.url,
		"request_count":    c.requestCount.Load(),
		"success_count":    c.successCount.Load(),
		"error_count":      c.errorCount.Load(),
		"circuit_open":     c.circuitOpen.Load(),
		"failure_count":    c.failureCount.Load(),
		"connection_state": c.getConnectionState(),
	}
}

// recordSuccess records a successful request and resets circuit breaker
func (c *SuiFullnodeClient) recordSuccess() {
	c.failureCount.Store(0)
	c.circuitOpen.Store(false)
}

// recordFailure records a failed request and potentially opens circuit breaker
func (c *SuiFullnodeClient) recordFailure() {
	failures := c.failureCount.Add(1)

	c.mu.Lock()
	c.lastFailure = time.Now()
	c.mu.Unlock()

	if failures >= c.maxFailures {
		if c.circuitOpen.CompareAndSwap(false, true) {
			log.Warn().
				Uint32("failures", failures).
				Uint32("threshold", c.maxFailures).
				Msg("Circuit breaker opened for fullnode client")
		}
	}
}

// isCircuitOpen checks if circuit breaker is open
func (c *SuiFullnodeClient) isCircuitOpen() bool {
	if !c.circuitOpen.Load() {
		return false
	}

	// Check if reset timeout has elapsed
	c.mu.RLock()
	lastFailure := c.lastFailure
	c.mu.RUnlock()

	if time.Since(lastFailure) > c.resetTimeout {
		// Try to close circuit breaker
		if c.circuitOpen.CompareAndSwap(true, false) {
			c.failureCount.Store(0)
			log.Info().Msg("Circuit breaker reset for fullnode client")
		}
		return false
	}

	return true
}

// getConnectionState returns the current gRPC connection state
func (c *SuiFullnodeClient) getConnectionState() string {
	c.mu.RLock()
	conn := c.conn
	c.mu.RUnlock()

	if conn == nil {
		return "disconnected"
	}

	return conn.GetState().String()
}
