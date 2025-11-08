package services

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	commonCtx "github.com/alphabatem/common/context"
	json "github.com/bytedance/sonic"
	"github.com/hxuan190/guppy_rpc/dto"
	pb "github.com/hxuan190/guppy_rpc/proto/sui/rpc/v2"
	"github.com/hxuan190/guppy_rpc/utils"
	"github.com/rs/zerolog/log"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// TransactionStoreInterface defines the interface for transaction storage
type TransactionStoreInterface interface {
	Get(ctx context.Context, digest string) (interface{}, error)
	GetStats() map[string]interface{}
}

type LedgerService struct {
	commonCtx.DefaultService
	pb.UnimplementedLedgerServiceServer
	dealerSvc        *DealerService
	checkpointSvc    *CheckpointService
	fullnodePool     *FullnodePool
	redisCache       *RedisCache
	bloomFilter      *BloomFilter
	chainID          string
	chainName        string
	lowestCheckpoint uint64
	requestTimeout   time.Duration
	mu               sync.RWMutex
}

const LEDGER_SVC = "ledger_svc"

func (svc *LedgerService) Id() string {
	return LEDGER_SVC
}

func (svc *LedgerService) Configure(ctx *commonCtx.Context) error {
	svc.chainID = os.Getenv("CHAIN_ID")
	if svc.chainID == "" {
		svc.chainID = "unknown"
	}

	svc.chainName = os.Getenv("CHAIN_NAME")
	if svc.chainName == "" {
		svc.chainName = "mainnet"
	}

	svc.lowestCheckpoint = 0

	// Set default request timeout (30 seconds)
	svc.requestTimeout = 30 * time.Second
	if timeoutStr := os.Getenv("LEDGER_REQUEST_TIMEOUT"); timeoutStr != "" {
		if timeout, err := time.ParseDuration(timeoutStr); err == nil {
			svc.requestTimeout = timeout
		}
	}

	return svc.DefaultService.Configure(ctx)
}

func (svc *LedgerService) Start() error {
	svc.dealerSvc = svc.Service(DEALER_SVC).(*DealerService)
	svc.checkpointSvc = svc.Service(CHECKPOINT_SVC).(*CheckpointService)

	svc.initializeOptimizations()

	log.Info().
		Str("chain_id", svc.chainID).
		Str("chain_name", svc.chainName).
		Dur("request_timeout", svc.requestTimeout).
		Msg("LedgerService started")
	return nil
}

// withTimeout creates a context with the configured timeout
func (svc *LedgerService) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, svc.requestTimeout)
}

func (svc *LedgerService) initializeOptimizations() {
	redisConfig := DefaultRedisCacheConfig()
	if os.Getenv("REDIS_CACHE_ENABLED") == "true" {
		redisConfig.Enabled = true
		if addr := os.Getenv("REDIS_ADDRESS"); addr != "" {
			redisConfig.Address = addr
		}
	}

	redisCache, err := NewRedisCache(redisConfig)
	if err != nil {
		log.Warn().Err(err).Msg("Failed to initialize Redis cache")
	} else {
		svc.redisCache = redisCache
	}

	bloomConfig := DefaultBloomFilterConfig()
	svc.bloomFilter = NewBloomFilter(bloomConfig)

	// Initialize fullnode pool
	poolConfig := DefaultFullnodePoolConfig()
	if endpoints := os.Getenv("FULLNODE_ENDPOINTS"); endpoints != "" {
		// Parse comma-separated endpoints
		poolConfig.Endpoints = strings.Split(strings.TrimSpace(endpoints), ",")
		for i := range poolConfig.Endpoints {
			poolConfig.Endpoints[i] = strings.TrimSpace(poolConfig.Endpoints[i])
		}
	}

	pool, err := NewFullnodePool(poolConfig)
	if err != nil {
		log.Warn().Err(err).Msg("Failed to initialize fullnode pool, using single client")
	} else {
		svc.fullnodePool = pool
	}

	log.Info().
		Bool("redis_enabled", svc.redisCache != nil && svc.redisCache.IsEnabled()).
		Bool("bloom_filter_enabled", svc.bloomFilter != nil).
		Bool("fullnode_pool_enabled", svc.fullnodePool != nil).
		Msg("Transaction optimizations initialized")
}

func (svc *LedgerService) Shutdown() {
	if svc.fullnodePool != nil {
		svc.fullnodePool.Close()
	}
	if svc.redisCache != nil {
		svc.redisCache.Close()
	}
	log.Info().Msg("LedgerService shutting down")
}

func (svc *LedgerService) GetServiceInfo(ctx context.Context, req *pb.GetServiceInfoRequest) (*pb.GetServiceInfoResponse, error) {
	checkpoint, err := svc.checkpointSvc.GetLatestCheckpoint(ctx)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get latest checkpoint")
		return nil, utils.NewProtoInternalError("failed to get checkpoint info")
	}

	svc.mu.RLock()
	lowestCheckpoint := svc.lowestCheckpoint
	svc.mu.RUnlock()

	timestamp := timestamppb.New(time.UnixMilli(int64(checkpoint.Timestamp)))

	response := &pb.GetServiceInfoResponse{
		ChainId:                          &svc.chainID,
		Chain:                            &svc.chainName,
		Epoch:                            &checkpoint.EpochID,
		CheckpointHeight:                 &checkpoint.SequenceNumber,
		Timestamp:                        timestamp,
		LowestAvailableCheckpoint:        &lowestCheckpoint,
		LowestAvailableCheckpointObjects: &lowestCheckpoint,
	}

	serverVersion := "lazycat-rpc-shard/1.0.0"
	response.Server = &serverVersion

	log.Debug().
		Str("chain_id", svc.chainID).
		Uint64("checkpoint", checkpoint.SequenceNumber).
		Uint64("epoch", checkpoint.EpochID).
		Msg("GetServiceInfo completed")

	return response, nil
}

func (svc *LedgerService) GetObject(ctx context.Context, req *pb.GetObjectRequest) (*pb.GetObjectResponse, error) {
	if err := utils.ValidateGetObjectRequest(req); err != nil {
		log.Warn().Err(err).Msg("Invalid GetObject request")
		return nil, utils.NewInvalidArgumentError("request", err.Error())
	}

	objectID := req.GetObjectId()
	version := req.GetVersion()

	dealerReq := &dto.DealerRequest{
		ID:     fmt.Sprintf("get_object_%d", time.Now().UnixNano()),
		Method: "sui_getObject",
		Params: []string{objectID},
	}

	if version > 0 {
		dealerReq.Params = append(dealerReq.Params, fmt.Sprintf("%d", version))
	}

	dealerResp, err := svc.dealerSvc.RouteRequest(ctx, dealerReq)
	if err != nil {
		log.Error().Err(err).Str("object_id", objectID).Msg("Failed to route GetObject request")
		return nil, utils.NewProtoInternalError("failed to query object")
	}

	dtoObj, err := svc.parseDealerObjectResponse(dealerResp)
	if err != nil {
		log.Error().Err(err).Str("object_id", objectID).Msg("Failed to parse object response")
		return nil, utils.NewProtoInternalError("failed to parse object")
	}

	protoObj, err := utils.DTOObjectToProto(dtoObj)
	if err != nil {
		log.Error().Err(err).Str("object_id", objectID).Msg("Failed to convert to proto")
		return nil, utils.NewProtoInternalError("failed to convert object")
	}

	if req.ReadMask != nil {
		protoObj = utils.ApplyFieldMaskToObject(protoObj, req.ReadMask)
	}

	log.Debug().
		Str("object_id", objectID).
		Uint64("version", version).
		Msg("GetObject completed")

	return &pb.GetObjectResponse{
		Object: protoObj,
	}, nil
}

func (svc *LedgerService) BatchGetObjects(ctx context.Context, req *pb.BatchGetObjectsRequest) (*pb.BatchGetObjectsResponse, error) {
	if err := utils.ValidateBatchGetObjectsRequest(req); err != nil {
		log.Warn().Err(err).Msg("Invalid BatchGetObjects request")
		return nil, utils.NewInvalidArgumentError("request", err.Error())
	}

	if len(req.Requests) == 0 {
		return &pb.BatchGetObjectsResponse{
			Objects: []*pb.GetObjectResult{},
		}, nil
	}

	mergedReqs := utils.MergeGetObjectRequests(req.Requests, req.ReadMask)

	objectIDs := make([]string, len(mergedReqs))
	objectVersions := make(map[string]uint64)
	for i, r := range mergedReqs {
		objectIDs[i] = r.GetObjectId()
		if r.Version != nil {
			objectVersions[r.GetObjectId()] = r.GetVersion()
		}
	}

	multiReq := &dto.MultiShardRequest{
		ID:        fmt.Sprintf("batch_get_objects_%d", time.Now().UnixNano()),
		Method:    "sui_multiGetObjects",
		ObjectIDs: objectIDs,
		Timeout:   30000,
	}

	aggResp, err := svc.dealerSvc.MultiShardRequest(ctx, multiReq)
	if err != nil {
		log.Error().Err(err).Int("count", len(objectIDs)).Msg("Failed to execute BatchGetObjects")
		return nil, utils.NewProtoInternalError("failed to query objects")
	}

	results := make([]*pb.GetObjectResult, 0, len(objectIDs))

	for _, result := range aggResp.Results {
		dtoObj, err := svc.parseResultToObject(result)
		if err != nil {
			log.Warn().Err(err).Msg("Failed to parse object in batch")
			results = append(results, &pb.GetObjectResult{
				Result: &pb.GetObjectResult_Error{
					Error: utils.NewInternalErrorStatus(err.Error()),
				},
			})
			continue
		}

		objResult, err := utils.DTOObjectToGetObjectResult(dtoObj)
		if err != nil {
			log.Warn().Err(err).Msg("Failed to convert object result")
			results = append(results, &pb.GetObjectResult{
				Result: &pb.GetObjectResult_Error{
					Error: utils.NewInternalErrorStatus(err.Error()),
				},
			})
			continue
		}

		if req.ReadMask != nil {
			if obj, ok := objResult.Result.(*pb.GetObjectResult_Object); ok {
				obj.Object = utils.ApplyFieldMaskToObject(obj.Object, req.ReadMask)
			}
		}

		results = append(results, objResult)
	}

	for _, shardErr := range aggResp.Errors {
		log.Warn().
			Str("shard_id", shardErr.ShardID).
			Str("error", shardErr.Error).
			Msg("Shard error in BatchGetObjects")
	}

	log.Debug().
		Int("requested", len(objectIDs)).
		Int("returned", len(results)).
		Int("errors", len(aggResp.Errors)).
		Msg("BatchGetObjects completed")

	return &pb.BatchGetObjectsResponse{
		Objects: results,
	}, nil
}

func (svc *LedgerService) GetTransaction(ctx context.Context, req *pb.GetTransactionRequest) (*pb.GetTransactionResponse, error) {
	if req.Digest == nil || *req.Digest == "" {
		return nil, utils.NewInvalidArgumentError("digest", "transaction digest is required")
	}

	digest := *req.Digest

	// Layer 1: Check Bloom filter for quick negative lookup
	if svc.bloomFilter != nil && !svc.bloomFilter.Test(digest) {
		log.Debug().Str("digest", digest).Msg("Bloom filter negative - querying fullnode")
		return svc.getTransactionFromFullnode(ctx, req)
	}

	// Layer 2: Try Redis L2 cache (fastest shared cache)
	if svc.redisCache != nil && svc.redisCache.IsEnabled() {
		tx, err := svc.getTransactionFromRedis(ctx, digest)
		if err == nil && tx != nil {
			log.Debug().Str("digest", digest).Msg("Transaction found in Redis cache")
			if svc.bloomFilter != nil {
				svc.bloomFilter.Add(digest)
			}
			return &pb.GetTransactionResponse{Transaction: &pb.ExecutedTransaction{Transaction: tx}}, nil
		}
	}

	// Layer 3: Broadcast to all shards (transaction could be on any shard)
	if svc.dealerSvc != nil {
		tx, err := svc.getTransactionFromShards(ctx, digest)
		if err == nil && tx != nil {
			log.Debug().Str("digest", digest).Msg("Transaction found in shards")
			svc.cacheTransaction(ctx, digest, tx)
			if svc.bloomFilter != nil {
				svc.bloomFilter.Add(digest)
			}
			return &pb.GetTransactionResponse{Transaction: &pb.ExecutedTransaction{Transaction: tx}}, nil
		}
	}

	// Layer 4: Query fullnode (historical transactions)
	resp, err := svc.getTransactionFromFullnode(ctx, req)
	if err != nil {
		return nil, err
	}

	if resp.Transaction != nil {
		svc.cacheTransaction(ctx, digest, resp.Transaction.Transaction)
	}

	return resp, nil
}

func (svc *LedgerService) BatchGetTransactions(ctx context.Context, req *pb.BatchGetTransactionsRequest) (*pb.BatchGetTransactionsResponse, error) {
	if len(req.Digests) == 0 {
		return &pb.BatchGetTransactionsResponse{
			Transactions: []*pb.GetTransactionResult{},
		}, nil
	}

	results := make([]*pb.GetTransactionResult, len(req.Digests))
	uncachedDigests := make([]string, 0, len(req.Digests))
	uncachedIndices := make([]int, 0, len(req.Digests))

	// Try to get transactions from cache layers
	for i, digest := range req.Digests {
		// Check bloom filter
		if svc.bloomFilter != nil && !svc.bloomFilter.Test(digest) {
			uncachedDigests = append(uncachedDigests, digest)
			uncachedIndices = append(uncachedIndices, i)
			continue
		}

		// Try Redis cache
		var tx *pb.Transaction
		if svc.redisCache != nil && svc.redisCache.IsEnabled() {
			cachedTx, err := svc.getTransactionFromRedis(ctx, digest)
			if err == nil && cachedTx != nil {
				tx = cachedTx
			}
		}

		if tx != nil {
			results[i] = &pb.GetTransactionResult{
				Result: &pb.GetTransactionResult_Transaction{
					Transaction: &pb.ExecutedTransaction{Transaction: tx},
				},
			}
		} else {
			uncachedDigests = append(uncachedDigests, digest)
			uncachedIndices = append(uncachedIndices, i)
		}
	}

	// Query fullnode for uncached transactions
	if len(uncachedDigests) > 0 {
		fullnodeReq := &pb.BatchGetTransactionsRequest{
			Digests: uncachedDigests,
		}

		fullnodeResp, err := svc.batchGetTransactionsFromFullnode(ctx, fullnodeReq)
		if err != nil {
			log.Warn().Err(err).Int("count", len(uncachedDigests)).Msg("Failed to get transactions from fullnode")
			// Fill in errors for uncached transactions
			for _, idx := range uncachedIndices {
				results[idx] = &pb.GetTransactionResult{
					Result: &pb.GetTransactionResult_Error{
						Error: utils.NewInternalErrorStatus("failed to retrieve transaction"),
					},
				}
			}
		} else {
			// Merge fullnode results
			for i, result := range fullnodeResp.Transactions {
				idx := uncachedIndices[i]
				results[idx] = result

				// Cache successful results
				if tx, ok := result.Result.(*pb.GetTransactionResult_Transaction); ok && tx.Transaction != nil {
					svc.cacheTransaction(ctx, uncachedDigests[i], tx.Transaction.Transaction)
				}
			}
		}
	}

	log.Debug().
		Int("total", len(req.Digests)).
		Int("cached", len(req.Digests)-len(uncachedDigests)).
		Int("fullnode", len(uncachedDigests)).
		Msg("BatchGetTransactions completed")

	return &pb.BatchGetTransactionsResponse{
		Transactions: results,
	}, nil
}

func (svc *LedgerService) GetCheckpoint(ctx context.Context, req *pb.GetCheckpointRequest) (*pb.GetCheckpointResponse, error) {
	if err := utils.ValidateGetCheckpointRequest(req); err != nil {
		log.Warn().Err(err).Msg("Invalid GetCheckpoint request")
		return nil, utils.NewInvalidArgumentError("request", err.Error())
	}

	var cacheKey string
	if seqNum := req.GetSequenceNumber(); seqNum > 0 {
		cacheKey = fmt.Sprintf("sui:cp:seq:%d", seqNum)
	} else if digest := req.GetDigest(); digest != "" {
		cacheKey = fmt.Sprintf("sui:cp:digest:%s", digest)
	}

	if cacheKey != "" && svc.redisCache != nil && svc.redisCache.IsEnabled() {
		if data, err := svc.redisCache.Get(ctx, cacheKey); err == nil {
			var checkpoint pb.Checkpoint
			if err := json.Unmarshal(data, &checkpoint); err == nil {
				resp := &pb.GetCheckpointResponse{Checkpoint: &checkpoint}
				if req.ReadMask != nil {
					resp.Checkpoint = utils.ApplyFieldMaskToCheckpoint(resp.Checkpoint, req.ReadMask)
				}
				log.Debug().Str("cache_key", cacheKey).Msg("Checkpoint cache hit")
				return resp, nil
			}
		}
	}

	resp, err := svc.getCheckpointFromFullnode(ctx, req)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get checkpoint from fullnode")
		return nil, utils.NewProtoInternalError("failed to retrieve checkpoint")
	}

	if cacheKey != "" && svc.redisCache != nil && resp.Checkpoint != nil {
		if data, err := json.Marshal(resp.Checkpoint); err == nil {
			svc.redisCache.Set(ctx, cacheKey, data, 24*time.Hour)
		}
	}

	if req.ReadMask != nil && resp.Checkpoint != nil {
		resp.Checkpoint = utils.ApplyFieldMaskToCheckpoint(resp.Checkpoint, req.ReadMask)
	}

	log.Debug().Interface("checkpoint_id", req.GetCheckpointId()).Msg("GetCheckpoint completed")
	return resp, nil
}

func (svc *LedgerService) GetEpoch(ctx context.Context, req *pb.GetEpochRequest) (*pb.GetEpochResponse, error) {
	if err := utils.ValidateGetEpochRequest(req); err != nil {
		log.Warn().Err(err).Msg("Invalid GetEpoch request")
		return nil, utils.NewInvalidArgumentError("request", err.Error())
	}

	cacheKey := fmt.Sprintf("sui:epoch:%d", req.GetEpoch())
	if svc.redisCache != nil && svc.redisCache.IsEnabled() {
		if data, err := svc.redisCache.Get(ctx, cacheKey); err == nil {
			var epoch pb.Epoch
			if err := json.Unmarshal(data, &epoch); err == nil {
				resp := &pb.GetEpochResponse{Epoch: &epoch}
				if req.ReadMask != nil {
					resp.Epoch = utils.ApplyFieldMaskToEpoch(resp.Epoch, req.ReadMask)
				}
				log.Debug().Uint64("epoch", req.GetEpoch()).Msg("Epoch cache hit")
				return resp, nil
			}
		}
	}

	resp, err := svc.getEpochFromFullnode(ctx, req)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get epoch from fullnode")
		return nil, utils.NewProtoInternalError("failed to retrieve epoch")
	}

	if svc.redisCache != nil && resp.Epoch != nil {
		if data, err := json.Marshal(resp.Epoch); err == nil {
			svc.redisCache.Set(ctx, cacheKey, data, 24*time.Hour)
		}
	}

	if req.ReadMask != nil && resp.Epoch != nil {
		resp.Epoch = utils.ApplyFieldMaskToEpoch(resp.Epoch, req.ReadMask)
	}

	log.Debug().Interface("epoch", req.GetEpoch()).Msg("GetEpoch completed")
	return resp, nil
}

// parseObjectMap parses a map into a SuiObject (shared logic)
func (svc *LedgerService) parseObjectMap(objMap map[string]interface{}) (*dto.SuiObject, error) {
	dtoObj := &dto.SuiObject{}
	if status, ok := objMap["status"].(string); ok {
		dtoObj.Status = dto.ObjectStatus(status)
	}

	if dataMap, ok := objMap["data"].(map[string]interface{}); ok {
		dtoObj.Data = &dto.ObjectData{}

		if objectID, ok := dataMap["objectId"].(string); ok {
			dtoObj.Data.ObjectID = objectID
		}
		if version, ok := dataMap["version"].(float64); ok {
			dtoObj.Data.Version = uint64(version)
		}
		if digest, ok := dataMap["digest"].(string); ok {
			dtoObj.Data.Digest = digest
		}
		if objType, ok := dataMap["type"].(string); ok {
			dtoObj.Data.Type = objType
		}
		if ownerMap, ok := dataMap["owner"].(map[string]interface{}); ok {
			dtoObj.Data.Owner = svc.parseOwner(ownerMap)
		}
		if prevTx, ok := dataMap["previousTransaction"].(string); ok {
			dtoObj.Data.PreviousTransaction = prevTx
		}
		if rebate, ok := dataMap["storageRebate"].(float64); ok {
			dtoObj.Data.StorageRebate = uint64(rebate)
		}
		if content, ok := dataMap["content"].(map[string]interface{}); ok {
			dtoObj.Data.Content = content
		}
	}

	return dtoObj, nil
}

func (svc *LedgerService) parseDealerObjectResponse(resp *dto.DealerResponse) (*dto.SuiObject, error) {
	if resp.Error != nil {
		return dto.NewNotFoundObject(), nil
	}

	if resp.Result == nil {
		return dto.NewNotFoundObject(), nil
	}

	objMap, ok := resp.Result.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid response format")
	}

	return svc.parseObjectMap(objMap)
}

func (svc *LedgerService) parseResultToObject(result interface{}) (*dto.SuiObject, error) {
	objMap, ok := result.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid result format")
	}

	return svc.parseObjectMap(objMap)
}

func (svc *LedgerService) parseOwner(ownerMap map[string]interface{}) dto.Owner {
	if addr, ok := ownerMap["AddressOwner"].(string); ok {
		return dto.NewAddressOwner(addr)
	}
	if objID, ok := ownerMap["ObjectOwner"].(string); ok {
		return dto.NewObjectOwner(objID)
	}
	if sharedMap, ok := ownerMap["Shared"].(map[string]interface{}); ok {
		if version, ok := sharedMap["initial_shared_version"].(float64); ok {
			return dto.NewSharedOwner(uint64(version))
		}
	}
	if immutable, ok := ownerMap["Immutable"].(bool); ok && immutable {
		return dto.NewImmutableOwner()
	}
	if immutableStr, ok := ownerMap["Immutable"].(string); ok && immutableStr == "Immutable" {
		return dto.NewImmutableOwner()
	}

	return dto.Owner{}
}

// getTransactionFromShards routes transaction query to specific shard based on digest hash
func (svc *LedgerService) getTransactionFromShards(ctx context.Context, digest string) (*pb.Transaction, error) {
	// Route to specific shard using digest hash (deterministic routing)
	shardID := svc.getShardForTransaction(digest)

	req := &dto.DealerRequest{
		ID:      fmt.Sprintf("get_tx_%s_%d", digest, time.Now().UnixNano()),
		Method:  "sui_getTransaction",
		Params:  []string{digest},
		Timeout: 5000,
	}

	// Query specific shard directly (much faster than broadcast)
	resp, err := svc.dealerSvc.RouteToShard(ctx, shardID, req)
	if err != nil {
		log.Debug().
			Err(err).
			Uint8("shard_id", shardID).
			Str("digest", digest).
			Msg("Failed to get transaction from shard, trying broadcast")

		// Fallback: broadcast to all shards (migration/rebalancing scenario)
		return svc.broadcastTransactionQuery(ctx, digest)
	}

	if resp.Error != nil {
		log.Debug().
			Uint8("shard_id", shardID).
			Str("digest", digest).
			Str("error", resp.Error.Message).
			Msg("Transaction not found on expected shard, trying broadcast")

		// Not found on expected shard, try broadcast
		return svc.broadcastTransactionQuery(ctx, digest)
	}

	if resp.Result == nil {
		return nil, fmt.Errorf("transaction not found")
	}

	resultBytes, err := json.Marshal(resp.Result)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal result: %w", err)
	}

	var tx pb.Transaction
	if err := json.Unmarshal(resultBytes, &tx); err != nil {
		return nil, fmt.Errorf("failed to unmarshal transaction: %w", err)
	}

	log.Debug().
		Uint8("shard_id", shardID).
		Str("digest", digest).
		Msg("Transaction found on shard")

	return &tx, nil
}

// getShardForTransaction determines which shard should store a transaction
// Uses consistent hashing based on digest to distribute transactions evenly
func (svc *LedgerService) getShardForTransaction(digest string) uint8 {
	if svc.dealerSvc == nil {
		return 0
	}

	// Use FNV-1a hash for fast, uniform distribution
	h := uint32(2166136261)
	for i := 0; i < len(digest); i++ {
		h ^= uint32(digest[i])
		h *= 16777619
	}

	// Get total shard count from dealer service
	shards := svc.dealerSvc.GetAllHealthyShards()
	if len(shards) == 0 {
		return 0
	}

	return uint8(h % uint32(len(shards)))
}

// broadcastTransactionQuery broadcasts to all shards (fallback)
func (svc *LedgerService) broadcastTransactionQuery(ctx context.Context, digest string) (*pb.Transaction, error) {
	req := &dto.DealerRequest{
		ID:      fmt.Sprintf("get_tx_broadcast_%s_%d", digest, time.Now().UnixNano()),
		Method:  "sui_getTransaction",
		Params:  []string{digest},
		Timeout: 5000,
	}

	aggResp, err := svc.dealerSvc.BroadcastRequest(ctx, req)
	if err != nil {
		return nil, err
	}

	for _, result := range aggResp.Results {
		if result == nil {
			continue
		}

		resultBytes, err := json.Marshal(result)
		if err != nil {
			log.Debug().Err(err).Msg("Failed to marshal result from shard")
			continue
		}

		var tx pb.Transaction
		if err := json.Unmarshal(resultBytes, &tx); err != nil {
			log.Debug().Err(err).Msg("Failed to unmarshal transaction from shard")
			continue
		}

		return &tx, nil
	}

	return nil, fmt.Errorf("transaction not found in any shard")
}

// getTransactionFromRedis retrieves a transaction from Redis cache
func (svc *LedgerService) getTransactionFromRedis(ctx context.Context, digest string) (*pb.Transaction, error) {
	cacheKey := fmt.Sprintf("sui:tx:%s", digest)
	data, err := svc.redisCache.Get(ctx, cacheKey)
	if err != nil {
		return nil, err
	}

	var tx pb.Transaction
	if err := json.Unmarshal(data, &tx); err != nil {
		return nil, fmt.Errorf("failed to unmarshal transaction: %w", err)
	}

	return &tx, nil
}

// getTransactionFromFullnode retrieves a transaction from fullnode
func (svc *LedgerService) getTransactionFromFullnode(ctx context.Context, req *pb.GetTransactionRequest) (*pb.GetTransactionResponse, error) {
	if svc.fullnodePool != nil {
		// Apply timeout to fullnode requests
		timeoutCtx, cancel := svc.withTimeout(ctx)
		defer cancel()
		return svc.fullnodePool.GetTransaction(timeoutCtx, req)
	}

	return nil, fmt.Errorf("no fullnode pool available")
}

// batchGetTransactionsFromFullnode retrieves multiple transactions from fullnode
func (svc *LedgerService) batchGetTransactionsFromFullnode(ctx context.Context, req *pb.BatchGetTransactionsRequest) (*pb.BatchGetTransactionsResponse, error) {
	if svc.fullnodePool != nil {
		// Apply timeout to fullnode requests
		timeoutCtx, cancel := svc.withTimeout(ctx)
		defer cancel()
		return svc.fullnodePool.BatchGetTransactions(timeoutCtx, req)
	}

	return nil, fmt.Errorf("no fullnode pool available")
}

// cacheTransaction stores a transaction in all cache layers
func (svc *LedgerService) cacheTransaction(ctx context.Context, digest string, tx *pb.Transaction) {
	// Add to bloom filter
	if svc.bloomFilter != nil {
		svc.bloomFilter.Add(digest)
	}

	// Add to Redis cache with sui:tx: prefix
	if svc.redisCache != nil && svc.redisCache.IsEnabled() {
		txData, err := json.Marshal(tx)
		if err == nil {
			cacheKey := fmt.Sprintf("sui:tx:%s", digest)
			if err := svc.redisCache.Set(ctx, cacheKey, txData, 24*time.Hour); err != nil {
				log.Debug().Err(err).Str("digest", digest).Msg("Failed to cache transaction in Redis")
			}
		}
	}

	log.Debug().Str("digest", digest).Msg("Cached transaction")
}

// getCheckpointFromFullnode retrieves a checkpoint from fullnode
func (svc *LedgerService) getCheckpointFromFullnode(ctx context.Context, req *pb.GetCheckpointRequest) (*pb.GetCheckpointResponse, error) {
	if svc.fullnodePool != nil {
		// Apply timeout to fullnode requests
		timeoutCtx, cancel := svc.withTimeout(ctx)
		defer cancel()
		return svc.fullnodePool.GetCheckpoint(timeoutCtx, req)
	}

	return nil, fmt.Errorf("no fullnode pool available")
}

// getEpochFromFullnode retrieves epoch information from fullnode
func (svc *LedgerService) getEpochFromFullnode(ctx context.Context, req *pb.GetEpochRequest) (*pb.GetEpochResponse, error) {
	if svc.fullnodePool != nil {
		// Apply timeout to fullnode requests
		timeoutCtx, cancel := svc.withTimeout(ctx)
		defer cancel()
		return svc.fullnodePool.GetEpoch(timeoutCtx, req)
	}

	return nil, fmt.Errorf("no fullnode pool available")
}
