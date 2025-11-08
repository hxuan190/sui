package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	commonCtx "github.com/alphabatem/common/context"
	"github.com/bytedance/sonic"
	"github.com/hxuan190/guppy_rpc/dto"
	pb "github.com/hxuan190/guppy_rpc/proto/shard/v1"
	"github.com/hxuan190/guppy_rpc/routing"
	"github.com/hxuan190/guppy_rpc/utils"
	"github.com/rs/zerolog/log"
)

type DealerService struct {
	commonCtx.DefaultService
	router       *routing.PrefixRouter
	routerMu     sync.RWMutex // Protects router access to prevent race conditions
	grpcPool     *GRPCPool
	healthMap    map[uint8]*ShardHealth
	healthMu     sync.RWMutex
	retryPolicy  *RetryPolicy
	closeCh      chan struct{}
	shardAddrs   map[uint8]string
	routingCache *RoutingCache
}

const DEALER_SVC = "dealer_svc"

func (svc *DealerService) Id() string {
	return DEALER_SVC
}

func (svc *DealerService) Configure(ctx *commonCtx.Context) error {
	return svc.DefaultService.Configure(ctx)
}

func (svc *DealerService) Start() error {
	shardCount, shardAddrs := svc.loadShardConfig()
	if shardCount == 0 {
		log.Warn().Msg("No shards configured, dealer service running in standalone mode")
		return nil
	}

	// Use write lock when initializing router to prevent race conditions
	svc.routerMu.Lock()
	svc.router = routing.NewPrefixRouter(shardCount)
	svc.routerMu.Unlock()

	svc.shardAddrs = shardAddrs
	svc.grpcPool = NewGRPCPool(shardAddrs)
	svc.healthMap = make(map[uint8]*ShardHealth)
	svc.closeCh = make(chan struct{})
	svc.retryPolicy = DefaultRetryPolicy()
	// Use LRU cache with 100k capacity to prevent unbounded growth
	svc.routingCache = NewRoutingCache(100000)

	for i := 0; i < shardCount; i++ {
		shardID := uint8(i)
		svc.healthMap[shardID] = NewShardHealth(shardID)
	}

	go svc.healthCheckWorker()

	log.Info().Int("shard_count", shardCount).Msg("DealerService started with PrefixRouter")
	return nil
}

// isRouterInitialized safely checks if the router is initialized
func (svc *DealerService) isRouterInitialized() bool {
	svc.routerMu.RLock()
	defer svc.routerMu.RUnlock()
	return svc.router != nil
}

func (svc *DealerService) Shutdown() {
	if svc.closeCh != nil {
		close(svc.closeCh)
	}
	if svc.grpcPool != nil {
		svc.grpcPool.Close()
	}
}

func (svc *DealerService) loadShardConfig() (int, map[uint8]string) {
	shardConfigStr := os.Getenv("SHARD_CONFIG")
	if shardConfigStr == "" {
		return 0, nil
	}

	var configs []struct {
		ID      uint8  `json:"id"`
		Address string `json:"address"`
	}

	if err := sonic.Unmarshal([]byte(shardConfigStr), &configs); err != nil {
		log.Error().Err(err).Msg("Failed to parse shard config")
		return 0, nil
	}

	shardAddrs := make(map[uint8]string)
	maxID := uint8(0)
	for _, cfg := range configs {
		shardAddrs[cfg.ID] = cfg.Address
		if cfg.ID > maxID {
			maxID = cfg.ID
		}
	}

	return int(maxID + 1), shardAddrs
}

func (svc *DealerService) RouteRequest(ctx context.Context, req *dto.DealerRequest) (*dto.DealerResponse, error) {
	if !svc.isRouterInitialized() {
		return nil, errors.New("dealer service not initialized")
	}

	if len(req.Params) == 0 {
		return nil, errors.New("no object ID provided")
	}

	objectID := req.Params[0]
	hexPrefix, err := utils.ExtractHexPrefix(objectID)
	if err != nil {
		return nil, fmt.Errorf("invalid object ID: %w", err)
	}

	svc.routerMu.RLock()
	shardID := svc.router.GetShard(hexPrefix)
	svc.routerMu.RUnlock()

	return svc.sendToShard(ctx, shardID, req)
}

func (svc *DealerService) RouteToShard(ctx context.Context, shardID uint8, req *dto.DealerRequest) (*dto.DealerResponse, error) {
	if !svc.isRouterInitialized() {
		return nil, errors.New("dealer service not initialized")
	}

	return svc.sendToShard(ctx, shardID, req)
}

func (svc *DealerService) BroadcastRequest(ctx context.Context, req *dto.DealerRequest) (*dto.AggregatedResponse, error) {
	if !svc.isRouterInitialized() {
		return nil, errors.New("dealer service not initialized")
	}

	healthyShards := svc.getHealthyShards()
	if len(healthyShards) == 0 {
		return nil, errors.New("no healthy shards available")
	}

	startTime := time.Now()
	var wg sync.WaitGroup
	results := make(chan *dto.DealerResponse, len(healthyShards))
	errs := make(chan dto.ShardError, len(healthyShards))

	for _, shardID := range healthyShards {
		wg.Add(1)
		go func(sid uint8) {
			defer wg.Done()
			resp, err := svc.sendToShard(ctx, sid, req)
			if err != nil {
				errs <- dto.ShardError{ShardID: fmt.Sprintf("%d", sid), Error: err.Error()}
				return
			}
			results <- resp
		}(shardID)
	}

	wg.Wait()
	close(results)
	close(errs)

	return svc.aggregateResponses(req.ID, results, errs, startTime), nil
}

func (svc *DealerService) BroadcastRequestStream(ctx context.Context, req *dto.DealerRequest, resultCh chan<- interface{}, errCh chan<- error) {
	defer close(resultCh)
	defer close(errCh)

	if !svc.isRouterInitialized() {
		errCh <- errors.New("dealer service not initialized")
		return
	}

	healthyShards := svc.getHealthyShards()
	if len(healthyShards) == 0 {
		errCh <- errors.New("no healthy shards available")
		return
	}

	var wg sync.WaitGroup
	shardResults := make(chan *dto.DealerResponse, len(healthyShards))
	shardErrors := make(chan dto.ShardError, len(healthyShards))

	for _, shardID := range healthyShards {
		wg.Add(1)
		go func(sid uint8) {
			defer wg.Done()
			resp, err := svc.sendToShard(ctx, sid, req)
			if err != nil {
				shardErrors <- dto.ShardError{ShardID: fmt.Sprintf("%d", sid), Error: err.Error()}
				return
			}
			shardResults <- resp
		}(shardID)
	}

	go func() {
		wg.Wait()
		close(shardResults)
		close(shardErrors)
	}()

	for {
		select {
		case <-ctx.Done():
			errCh <- ctx.Err()
			return
		case resp, ok := <-shardResults:
			if !ok {
				shardResults = nil
				if shardErrors == nil {
					return
				}
				continue
			}
			if resp.Result != nil {
				if resultList, ok := resp.Result.([]interface{}); ok {
					for _, item := range resultList {
						select {
						case resultCh <- item:
						case <-ctx.Done():
							errCh <- ctx.Err()
							return
						}
					}
				} else {
					select {
					case resultCh <- resp.Result:
					case <-ctx.Done():
						errCh <- ctx.Err()
						return
					}
				}
			}
		case shardErr, ok := <-shardErrors:
			if !ok {
				shardErrors = nil
				if shardResults == nil {
					return
				}
				continue
			}
			log.Warn().
				Str("shard_id", shardErr.ShardID).
				Str("error", shardErr.Error).
				Msg("Shard error in stream")
		}
	}
}

func (svc *DealerService) MultiShardRequest(ctx context.Context, req *dto.MultiShardRequest) (*dto.AggregatedResponse, error) {
	if !svc.isRouterInitialized() {
		return nil, errors.New("dealer service not initialized")
	}

	shardMap := svc.routeMultipleObjectIDs(req.ObjectIDs)
	if len(shardMap) == 0 {
		return nil, errors.New("no valid object IDs to route")
	}

	startTime := time.Now()
	var wg sync.WaitGroup
	results := make(chan *dto.DealerResponse, len(shardMap))
	errs := make(chan dto.ShardError, len(shardMap))

	for shardID, objectIDs := range shardMap {
		if !svc.isHealthy(shardID) {
			continue
		}

		wg.Add(1)
		go func(sid uint8, oids []string) {
			defer wg.Done()
			dealerReq := &dto.DealerRequest{
				ID:      req.ID,
				Method:  req.Method,
				Params:  oids,
				Timeout: req.Timeout,
			}
			resp, err := svc.sendToShard(ctx, sid, dealerReq)
			if err != nil {
				errs <- dto.ShardError{ShardID: fmt.Sprintf("%d", sid), Error: err.Error()}
				return
			}
			results <- resp
		}(shardID, objectIDs)
	}

	wg.Wait()
	close(results)
	close(errs)

	return svc.aggregateResponses(req.ID, results, errs, startTime), nil
}

func (svc *DealerService) routeMultipleObjectIDs(objectIDs []string) map[uint8][]string {
	result := make(map[uint8][]string)

	for _, objectID := range objectIDs {
		// Try cache first
		shardID, cached := svc.routingCache.Get(objectID)

		if !cached {
			// Cache miss - compute
			hexPrefix, err := utils.ExtractHexPrefix(objectID)
			if err != nil {
				continue
			}

			svc.routerMu.RLock()
			shardID = svc.router.GetShard(hexPrefix)
			svc.routerMu.RUnlock()

			// Update cache (LRU will handle eviction automatically)
			svc.routingCache.Set(objectID, shardID)
		}

		result[shardID] = append(result[shardID], objectID)
	}

	return result
}

func (svc *DealerService) sendToShard(ctx context.Context, shardID uint8, req *dto.DealerRequest) (*dto.DealerResponse, error) {
	health := svc.getHealth(shardID)
	if !health.ShouldRetry() {
		return nil, fmt.Errorf("shard %d is unhealthy", shardID)
	}

	timeout := 10 * time.Second
	if req.Timeout > 0 {
		timeout = time.Duration(req.Timeout) * time.Millisecond
	}

	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var pbResp *pb.DealerResponse
	startTime := time.Now()

	err := svc.retryPolicy.Execute(reqCtx, func() error {
		conn, err := svc.grpcPool.GetConnection(reqCtx, shardID)
		if err != nil {
			return err
		}

		client := pb.NewDealerServiceClient(conn.GetConn())
		pbReq := &pb.DealerRequest{
			Id:      req.ID,
			Method:  req.Method,
			Params:  req.Params,
			Timeout: int32(req.Timeout),
		}

		pbResp, err = client.RouteRequest(reqCtx, pbReq)
		return err
	})

	duration := time.Since(startTime)

	if err != nil {
		health.MarkFailure()
		log.Error().Err(err).Uint8("shard_id", shardID).Msg("Shard request failed")
		return nil, err
	}

	health.MarkSuccess()

	dealerResp := &dto.DealerResponse{
		ID:       pbResp.Id,
		ShardID:  fmt.Sprintf("%d", shardID),
		Duration: duration.Milliseconds(),
	}

	if pbResp.Result != nil {
		if err := sonic.Unmarshal(pbResp.Result, &dealerResp.Result); err != nil {
			return nil, fmt.Errorf("failed to unmarshal result: %w", err)
		}
	}

	if pbResp.Error != nil {
		dealerResp.Error = &dto.ErrorInfo{
			Code:    pbResp.Error.Code,
			Message: pbResp.Error.Message,
		}
	}

	return dealerResp, nil
}

func (svc *DealerService) aggregateResponses(requestID string, results chan *dto.DealerResponse, errors chan dto.ShardError, startTime time.Time) *dto.AggregatedResponse {
	agg := &dto.AggregatedResponse{
		ID:        requestID,
		Results:   make([]interface{}, 0),
		Errors:    make([]dto.ShardError, 0),
		ShardInfo: make(map[string]*dto.ShardMetrics),
		TotalTime: time.Since(startTime).Milliseconds(),
	}

	for resp := range results {
		agg.Results = append(agg.Results, resp.Result)
		agg.ShardInfo[resp.ShardID] = &dto.ShardMetrics{
			ShardID:      resp.ShardID,
			ResponseTime: resp.Duration,
			Success:      true,
			Timestamp:    time.Now(),
		}
	}

	for err := range errors {
		agg.Errors = append(agg.Errors, err)
		agg.ShardInfo[err.ShardID] = &dto.ShardMetrics{
			ShardID:   err.ShardID,
			Success:   false,
			Timestamp: time.Now(),
		}
	}

	return agg
}

func (svc *DealerService) getHealthyShards() []uint8 {
	svc.healthMu.RLock()
	defer svc.healthMu.RUnlock()

	if !svc.isRouterInitialized() {
		return nil
	}

	svc.routerMu.RLock()
	allShards := svc.router.GetAllShards()
	svc.routerMu.RUnlock()

	healthyShards := make([]uint8, 0, len(allShards))
	for _, shardID := range allShards {
		if health, exists := svc.healthMap[shardID]; exists && health.GetHealth() {
			healthyShards = append(healthyShards, shardID)
		}
	}
	return healthyShards
}

func (svc *DealerService) isHealthy(shardID uint8) bool {
	health := svc.getHealth(shardID)
	return health.GetHealth()
}

func (svc *DealerService) getHealth(shardID uint8) *ShardHealth {
	svc.healthMu.RLock()
	defer svc.healthMu.RUnlock()

	if health, exists := svc.healthMap[shardID]; exists {
		return health
	}
	return NewShardHealth(shardID)
}

func (svc *DealerService) healthCheckWorker() {
	if !svc.isRouterInitialized() {
		return
	}

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-svc.closeCh:
			return
		case <-ticker.C:
			svc.performHealthChecks()
		}
	}
}

func (svc *DealerService) performHealthChecks() {
	svc.routerMu.RLock()
	allShards := svc.router.GetAllShards()
	svc.routerMu.RUnlock()

	for _, shardID := range allShards {
		go func(sid uint8) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			conn, err := svc.grpcPool.GetConnection(ctx, sid)
			if err != nil {
				health := svc.getHealth(sid)
				health.MarkFailure()
				log.Debug().Err(err).Uint8("shard_id", sid).Msg("Health check connection failed")
				return
			}

			client := pb.NewDealerServiceClient(conn.GetConn())
			pbReq := &pb.HealthCheckRequest{
				ShardId: fmt.Sprintf("%d", sid),
			}

			_, err = client.HealthCheck(ctx, pbReq)
			health := svc.getHealth(sid)
			if err != nil {
				health.MarkFailure()
				log.Debug().Err(err).Uint8("shard_id", sid).Msg("Health check failed")
			} else {
				health.MarkSuccess()
			}
		}(shardID)
	}
}

func (svc *DealerService) GetShardStatus() map[string]interface{} {
	if !svc.isRouterInitialized() {
		return map[string]interface{}{"status": "disabled"}
	}

	svc.healthMu.RLock()
	defer svc.healthMu.RUnlock()

	status := make(map[string]interface{})
	for shardID, health := range svc.healthMap {
		health.mu.RLock()
		status[fmt.Sprintf("%d", shardID)] = map[string]interface{}{
			"healthy":           health.IsHealthy,
			"failure_count":     health.FailureCount,
			"last_failure_time": health.LastFailureTime,
			"last_success_time": health.LastSuccessTime,
		}
		health.mu.RUnlock()
	}

	return status
}

func (svc *DealerService) RouteObjectRequest(ctx context.Context, objectID string) (uint8, error) {
	if !svc.isRouterInitialized() {
		return 0, errors.New("dealer service not initialized")
	}

	// Check cache first
	if shardID, ok := svc.routingCache.Get(objectID); ok {
		return shardID, nil
	}

	// Cache miss - compute and store
	hexPrefix, err := utils.ExtractHexPrefix(objectID)
	if err != nil {
		return 0, fmt.Errorf("invalid object ID: %w", err)
	}

	svc.routerMu.RLock()
	shardID := svc.router.GetShard(hexPrefix)
	svc.routerMu.RUnlock()

	// Update cache (LRU will handle eviction automatically)
	svc.routingCache.Set(objectID, shardID)

	return shardID, nil
}

func (svc *DealerService) QueryObjectFromShard(ctx context.Context, objectID string, method string) (*dto.DealerResponse, error) {
	shardID, err := svc.RouteObjectRequest(ctx, objectID)
	if err != nil {
		return nil, err
	}

	req := &dto.DealerRequest{
		ID:      fmt.Sprintf("%s-%s-%d", method, objectID, time.Now().UnixNano()),
		Method:  method,
		Params:  []string{objectID},
		Timeout: 10000,
	}

	return svc.sendToShard(ctx, shardID, req)
}

func (svc *DealerService) QueryMultipleObjectsFromShards(ctx context.Context, objectIDs []string, method string) (*dto.AggregatedResponse, error) {
	shardMap, err := svc.RouteMultipleObjects(ctx, objectIDs)
	if err != nil {
		return nil, err
	}

	multiReq := &dto.MultiShardRequest{
		ID:        fmt.Sprintf("%s-batch-%d", method, time.Now().UnixNano()),
		Method:    method,
		ObjectIDs: objectIDs,
		Timeout:   10000,
	}

	startTime := time.Now()
	var wg sync.WaitGroup
	results := make(chan *dto.DealerResponse, len(shardMap))
	errs := make(chan dto.ShardError, len(shardMap))

	for shardID, oids := range shardMap {
		if !svc.isHealthy(shardID) {
			continue
		}

		wg.Add(1)
		go func(sid uint8, objects []string) {
			defer wg.Done()
			req := &dto.DealerRequest{
				ID:      fmt.Sprintf("%s-%d", multiReq.ID, sid),
				Method:  method,
				Params:  objects,
				Timeout: multiReq.Timeout,
			}
			resp, err := svc.sendToShard(ctx, sid, req)
			if err != nil {
				errs <- dto.ShardError{ShardID: fmt.Sprintf("%d", sid), Error: err.Error()}
				return
			}
			results <- resp
		}(shardID, oids)
	}

	wg.Wait()
	close(results)
	close(errs)

	return svc.aggregateResponses(multiReq.ID, results, errs, startTime), nil
}

func (svc *DealerService) BroadcastQueryToShards(ctx context.Context, method string, params []string) (*dto.AggregatedResponse, error) {
	// Extract timeout from context if available, otherwise use default
	timeout := int(10000) // Default 10 seconds in milliseconds
	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline)
		if remaining > 0 {
			timeout = int(remaining.Milliseconds())
		}
	}

	req := &dto.DealerRequest{
		ID:      fmt.Sprintf("%s-broadcast-%d", method, time.Now().UnixNano()),
		Method:  method,
		Params:  params,
		Timeout: timeout,
	}

	return svc.BroadcastRequest(ctx, req)
}

func (svc *DealerService) RouteMultipleObjects(ctx context.Context, objectIDs []string) (map[uint8][]string, error) {
	if !svc.isRouterInitialized() {
		return nil, errors.New("dealer service not initialized")
	}

	return svc.routeMultipleObjectIDs(objectIDs), nil
}

func (svc *DealerService) GetAllHealthyShards() []uint8 {
	return svc.getHealthyShards()
}

func (svc *DealerService) GetShardAddress(shardID uint8) (string, error) {
	if svc.shardAddrs == nil {
		return "", errors.New("shard addresses not initialized")
	}

	addr, exists := svc.shardAddrs[shardID]
	if !exists {
		return "", fmt.Errorf("shard %d not found", shardID)
	}

	return addr, nil
}
