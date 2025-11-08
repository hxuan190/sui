package services

import (
	"context"
	"os"
	"sort"
	"strings"

	commonCtx "github.com/alphabatem/common/context"
	json "github.com/bytedance/sonic"
	"github.com/hxuan190/guppy_rpc/dto"
	pb "github.com/hxuan190/guppy_rpc/proto/sui/rpc/v2"
	"github.com/hxuan190/guppy_rpc/utils"
	"github.com/rs/zerolog/log"
)

type StateService struct {
	commonCtx.DefaultService
	pb.UnimplementedStateServiceServer
	dealerSvc     *DealerService
	fullnodePool  *FullnodePool
	chainID       string
	chainName     string
	useShardQuery bool
}

const STATE_SVC = "state_svc"

func (svc *StateService) Id() string {
	return STATE_SVC
}

func (svc *StateService) Configure(ctx *commonCtx.Context) error {
	svc.chainID = os.Getenv("CHAIN_ID")
	if svc.chainID == "" {
		svc.chainID = "unknown"
	}

	svc.chainName = os.Getenv("CHAIN_NAME")
	if svc.chainName == "" {
		svc.chainName = "mainnet"
	}

	svc.useShardQuery = os.Getenv("STATE_USE_SHARD_QUERY") == "true"

	return svc.DefaultService.Configure(ctx)
}

func (svc *StateService) Start() error {
	svc.dealerSvc = svc.Service(DEALER_SVC).(*DealerService)

	svc.initializeFullnodePool()

	log.Info().
		Str("chain_id", svc.chainID).
		Str("chain_name", svc.chainName).
		Bool("use_shard_query", svc.useShardQuery).
		Msg("StateService started")
	return nil
}

// initializeFullnodePool sets up the fullnode pool for state queries
func (svc *StateService) initializeFullnodePool() {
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
		log.Error().Err(err).Msg("Failed to initialize fullnode pool for StateService")
	} else {
		svc.fullnodePool = pool
		log.Info().
			Int("endpoints", len(poolConfig.Endpoints)).
			Msg("Fullnode pool initialized for StateService")
	}
}

func (svc *StateService) Shutdown() {
	if svc.fullnodePool != nil {
		svc.fullnodePool.Close()
	}
}

// ListOwnedObjects retrieves objects owned by an address
func (svc *StateService) ListOwnedObjects(ctx context.Context, req *pb.ListOwnedObjectsRequest) (*pb.ListOwnedObjectsResponse, error) {
	if err := utils.ValidateListOwnedObjectsRequest(req); err != nil {
		log.Warn().Err(err).Msg("Invalid ListOwnedObjects request")
		return nil, utils.NewInvalidArgumentError("request", err.Error())
	}

	pageSize := req.GetPageSize()
	if pageSize == 0 {
		pageSize = 50
		req.PageSize = &pageSize
	}

	if svc.useShardQuery && svc.dealerSvc != nil {
		return svc.listOwnedObjectsFromShards(ctx, req)
	}

	if svc.fullnodePool == nil {
		log.Error().Msg("Fullnode pool not available")
		return nil, utils.NewProtoInternalError("fullnode pool not available")
	}

	resp, err := svc.fullnodePool.ListOwnedObjects(ctx, req)
	if err != nil {
		log.Error().
			Err(err).
			Str("owner", req.GetOwner()).
			Msg("Failed to query owned objects")
		return nil, utils.NewProtoInternalError("failed to query owned objects")
	}

	if req.ReadMask != nil && len(resp.Objects) > 0 {
		for i, obj := range resp.Objects {
			resp.Objects[i] = utils.ApplyFieldMaskToObject(obj, req.ReadMask)
		}
	}

	log.Debug().
		Str("owner", req.GetOwner()).
		Int("objects_count", len(resp.Objects)).
		Bool("has_next_page", len(resp.NextPageToken) > 0).
		Msg("ListOwnedObjects completed")

	return resp, nil
}

func (svc *StateService) listOwnedObjectsFromShards(ctx context.Context, req *pb.ListOwnedObjectsRequest) (*pb.ListOwnedObjectsResponse, error) {
	owner := req.GetOwner()
	pageSize := req.GetPageSize()

	aggResp, err := svc.dealerSvc.BroadcastQueryToShards(ctx, "sui_getOwnedObjects", []string{owner})
	if err != nil {
		log.Error().Err(err).Str("owner", owner).Msg("Failed to broadcast query to shards")
		return nil, utils.NewProtoInternalError("failed to query shards")
	}

	// Pre-allocate with estimated capacity to prevent memory leak
	estimatedCapacity := len(aggResp.Results) * 50 // Estimate 50 objects per shard
	allObjects := make([]*pb.Object, 0, estimatedCapacity)

	var totalObjects, validObjects, errorCount int

	for _, result := range aggResp.Results {
		if result == nil {
			continue
		}

		resultBytes, err := json.Marshal(result)
		if err != nil {
			log.Warn().Err(err).Msg("Failed to marshal shard result")
			continue
		}

		var objects []*dto.SuiObject
		if err := json.Unmarshal(resultBytes, &objects); err != nil {
			log.Warn().Err(err).Msg("Failed to unmarshal objects from shard")
			continue
		}

		totalObjects += len(objects)

		for _, obj := range objects {
			// Validate object structure
			if obj == nil || obj.Data == nil || obj.Data.ObjectID == "" {
				errorCount++
				continue
			}

			pbObj := svc.convertDTOToProtoObject(obj)
			if pbObj != nil {
				allObjects = append(allObjects, pbObj)
				validObjects++
			} else {
				errorCount++
			}
		}
	}

	// Fail if too many malformed objects (>50% error rate)
	if totalObjects > 0 && errorCount > totalObjects/2 {
		log.Error().
			Str("owner", owner).
			Int("total_objects", totalObjects).
			Int("valid_objects", validObjects).
			Int("error_count", errorCount).
			Msg("Too many malformed objects from shards")
		return nil, utils.NewProtoInternalError("too many malformed objects from shards")
	}

	sort.Slice(allObjects, func(i, j int) bool {
		return allObjects[i].GetObjectId() < allObjects[j].GetObjectId()
	})

	startIdx := 0
	if req.PageToken != nil {
		lastObjectID := string(req.PageToken)
		for i, obj := range allObjects {
			// Use >= to include the cursor position (fix off-by-one bug)
			if obj.GetObjectId() >= lastObjectID {
				startIdx = i
				break
			}
		}
	}

	endIdx := startIdx + int(pageSize)
	if endIdx > len(allObjects) {
		endIdx = len(allObjects)
	}

	pagedObjects := allObjects[startIdx:endIdx]

	var nextPageToken []byte
	if endIdx < len(allObjects) {
		nextPageToken = []byte(allObjects[endIdx-1].GetObjectId())
	}

	if req.ReadMask != nil && len(pagedObjects) > 0 {
		for i, obj := range pagedObjects {
			pagedObjects[i] = utils.ApplyFieldMaskToObject(obj, req.ReadMask)
		}
	}

	log.Debug().
		Str("owner", owner).
		Int("total_objects", len(allObjects)).
		Int("returned_objects", len(pagedObjects)).
		Bool("has_next_page", len(nextPageToken) > 0).
		Msg("ListOwnedObjects from shards completed")

	return &pb.ListOwnedObjectsResponse{
		Objects:       pagedObjects,
		NextPageToken: nextPageToken,
	}, nil
}

// GetBalance retrieves the balance of a specific coin type for an address
func (svc *StateService) GetBalance(ctx context.Context, req *pb.GetBalanceRequest) (*pb.GetBalanceResponse, error) {
	if err := utils.ValidateGetBalanceRequest(req); err != nil {
		log.Warn().Err(err).Msg("Invalid GetBalance request")
		return nil, utils.NewInvalidArgumentError("request", err.Error())
	}

	if svc.useShardQuery && svc.dealerSvc != nil {
		return svc.getBalanceFromShards(ctx, req)
	}

	if svc.fullnodePool == nil {
		log.Error().Msg("Fullnode pool not available")
		return nil, utils.NewProtoInternalError("fullnode pool not available")
	}

	resp, err := svc.fullnodePool.GetBalance(ctx, req)
	if err != nil {
		log.Error().
			Err(err).
			Str("owner", req.GetOwner()).
			Str("coin_type", req.GetCoinType()).
			Msg("Failed to query balance")
		return nil, utils.NewProtoInternalError("failed to query balance")
	}

	log.Debug().
		Str("owner", req.GetOwner()).
		Str("coin_type", req.GetCoinType()).
		Msg("GetBalance completed")

	return resp, nil
}

func (svc *StateService) getBalanceFromShards(ctx context.Context, req *pb.GetBalanceRequest) (*pb.GetBalanceResponse, error) {
	owner := req.GetOwner()
	coinType := req.GetCoinType()

	aggResp, err := svc.dealerSvc.BroadcastQueryToShards(ctx, "sui_getBalance", []string{owner, coinType})
	if err != nil {
		log.Error().Err(err).Str("owner", owner).Str("coin_type", coinType).Msg("Failed to broadcast balance query to shards")
		return nil, utils.NewProtoInternalError("failed to query shards")
	}

	var totalBalance uint64
	for _, result := range aggResp.Results {
		if result == nil {
			continue
		}

		resultBytes, err := json.Marshal(result)
		if err != nil {
			log.Warn().Err(err).Msg("Failed to marshal shard balance result")
			continue
		}

		var balance pb.Balance
		if err := json.Unmarshal(resultBytes, &balance); err != nil {
			log.Warn().Err(err).Msg("Failed to unmarshal balance from shard")
			continue
		}

		if balance.Balance != nil {
			totalBalance += *balance.Balance
		}
	}

	log.Debug().
		Str("owner", owner).
		Str("coin_type", coinType).
		Uint64("balance", totalBalance).
		Msg("GetBalance from shards completed")

	return &pb.GetBalanceResponse{
		Balance: &pb.Balance{
			CoinType: &coinType,
			Balance:  &totalBalance,
		},
	}, nil
}

// ListBalances retrieves all coin balances for an address
func (svc *StateService) ListBalances(ctx context.Context, req *pb.ListBalancesRequest) (*pb.ListBalancesResponse, error) {
	if err := utils.ValidateListBalancesRequest(req); err != nil {
		log.Warn().Err(err).Msg("Invalid ListBalances request")
		return nil, utils.NewInvalidArgumentError("request", err.Error())
	}

	pageSize := req.GetPageSize()
	if pageSize == 0 {
		pageSize = 50
		req.PageSize = &pageSize
	}

	if svc.useShardQuery && svc.dealerSvc != nil {
		return svc.listBalancesFromShards(ctx, req)
	}

	if svc.fullnodePool == nil {
		log.Error().Msg("Fullnode pool not available")
		return nil, utils.NewProtoInternalError("fullnode pool not available")
	}

	resp, err := svc.fullnodePool.ListBalances(ctx, req)
	if err != nil {
		log.Error().
			Err(err).
			Str("owner", req.GetOwner()).
			Msg("Failed to query balances")
		return nil, utils.NewProtoInternalError("failed to query balances")
	}

	log.Debug().
		Str("owner", req.GetOwner()).
		Int("balances_count", len(resp.Balances)).
		Bool("has_next_page", len(resp.NextPageToken) > 0).
		Msg("ListBalances completed")

	return resp, nil
}

func (svc *StateService) listBalancesFromShards(ctx context.Context, req *pb.ListBalancesRequest) (*pb.ListBalancesResponse, error) {
	owner := req.GetOwner()

	aggResp, err := svc.dealerSvc.BroadcastQueryToShards(ctx, "sui_getBalances", []string{owner})
	if err != nil {
		log.Error().Err(err).Str("owner", owner).Msg("Failed to broadcast balance query to shards")
		return nil, utils.NewProtoInternalError("failed to query shards")
	}

	// Add size limit to prevent DoS vulnerability
	const maxCoinsPerOwner = 10000
	balanceMap := make(map[string]*pb.Balance)

	for _, result := range aggResp.Results {
		if result == nil {
			continue
		}

		resultBytes, err := json.Marshal(result)
		if err != nil {
			log.Warn().Err(err).Msg("Failed to marshal shard balance result")
			continue
		}

		var balances []*pb.Balance
		if err := json.Unmarshal(resultBytes, &balances); err != nil {
			log.Warn().Err(err).Msg("Failed to unmarshal balances from shard")
			continue
		}

		for _, bal := range balances {
			if bal == nil || bal.CoinType == nil {
				continue
			}

			coinType := *bal.CoinType
			if existing, exists := balanceMap[coinType]; exists {
				if existing.Balance != nil && bal.Balance != nil {
					total := *existing.Balance + *bal.Balance
					existing.Balance = &total
				}
			} else {
				// Check size limit before adding new coin type
				if len(balanceMap) >= maxCoinsPerOwner {
					log.Warn().
						Str("owner", owner).
						Int("max_coins", maxCoinsPerOwner).
						Msg("Exceeded maximum coin types per owner")
					return nil, utils.NewInvalidArgumentError("balances", "too many coin types")
				}
				balanceMap[coinType] = bal
			}
		}
	}

	var allBalances []*pb.Balance
	for _, bal := range balanceMap {
		allBalances = append(allBalances, bal)
	}

	sort.Slice(allBalances, func(i, j int) bool {
		return allBalances[i].GetCoinType() < allBalances[j].GetCoinType()
	})

	log.Debug().
		Str("owner", owner).
		Int("balances_count", len(allBalances)).
		Msg("ListBalances from shards completed")

	return &pb.ListBalancesResponse{
		Balances: allBalances,
	}, nil
}

// GetCoinInfo retrieves metadata about a coin type
func (svc *StateService) GetCoinInfo(ctx context.Context, req *pb.GetCoinInfoRequest) (*pb.GetCoinInfoResponse, error) {
	// Validate request
	if err := utils.ValidateGetCoinInfoRequest(req); err != nil {
		log.Warn().Err(err).Msg("Invalid GetCoinInfo request")
		return nil, utils.NewInvalidArgumentError("request", err.Error())
	}

	// Check if fullnode pool is available
	if svc.fullnodePool == nil {
		log.Error().Msg("Fullnode pool not available")
		return nil, utils.NewProtoInternalError("fullnode pool not available")
	}

	// Query fullnode pool
	resp, err := svc.fullnodePool.GetCoinInfo(ctx, req)
	if err != nil {
		log.Error().
			Err(err).
			Str("coin_type", req.GetCoinType()).
			Msg("Failed to query coin info")
		return nil, utils.NewProtoInternalError("failed to query coin info")
	}

	log.Debug().
		Str("coin_type", req.GetCoinType()).
		Msg("GetCoinInfo completed")

	return resp, nil
}

func (svc *StateService) convertDTOToProtoObject(dtoObj *dto.SuiObject) *pb.Object {
	if dtoObj == nil || dtoObj.Data == nil {
		return nil
	}

	obj := &pb.Object{}

	if dtoObj.Data.ObjectID != "" {
		obj.ObjectId = &dtoObj.Data.ObjectID
	}

	if dtoObj.Data.Version > 0 {
		obj.Version = &dtoObj.Data.Version
	}

	if dtoObj.Data.Digest != "" {
		obj.Digest = &dtoObj.Data.Digest
	}

	if dtoObj.Data.Type != "" {
		obj.ObjectType = &dtoObj.Data.Type
	}

	if dtoObj.Data.Owner.Type != "" {
		pbOwner := &pb.Owner{}
		switch dtoObj.Data.Owner.Type {
		case dto.OwnerTypeAddress:
			kind := pb.Owner_ADDRESS
			pbOwner.Kind = &kind
			pbOwner.Address = &dtoObj.Data.Owner.Address
		case dto.OwnerTypeObject:
			kind := pb.Owner_OBJECT
			pbOwner.Kind = &kind
			pbOwner.Address = &dtoObj.Data.Owner.ObjectID
		case dto.OwnerTypeShared:
			kind := pb.Owner_SHARED
			pbOwner.Kind = &kind
			pbOwner.Version = &dtoObj.Data.Owner.Version
		case dto.OwnerTypeImmutable:
			kind := pb.Owner_IMMUTABLE
			pbOwner.Kind = &kind
		}
		obj.Owner = pbOwner
	}

	// Add missing fields to prevent data loss
	if dtoObj.Data.PreviousTransaction != "" {
		obj.PreviousTransaction = &dtoObj.Data.PreviousTransaction
	}

	if dtoObj.Data.StorageRebate > 0 {
		obj.StorageRebate = &dtoObj.Data.StorageRebate
	}

	// if len(dtoObj.Data.BcsBytes) > 0 {
	// 	obj.Bcs = &pb.Bcs{Data: dtoObj.Data.BcsBytes}
	// }

	// if len(dtoObj.Data.Content) > 0 {
	// 	// Convert content map to JSON value
	// 	contentBytes, err := json.Marshal(dtoObj.Data.Content)
	// 	if err == nil {
	// 		obj.Json = &structpb.Value{Value: contentBytes}
	// 	}
	// }

	return obj
}

// ListDynamicFields retrieves dynamic fields for a parent object
func (svc *StateService) ListDynamicFields(ctx context.Context, req *pb.ListDynamicFieldsRequest) (*pb.ListDynamicFieldsResponse, error) {
	if err := utils.ValidateListDynamicFieldsRequest(req); err != nil {
		log.Warn().Err(err).Msg("Invalid ListDynamicFields request")
		return nil, utils.NewInvalidArgumentError("request", err.Error())
	}

	pageSize := req.GetPageSize()
	if pageSize == 0 {
		pageSize = 50
		req.PageSize = &pageSize
	}

	if svc.useShardQuery && svc.dealerSvc != nil {
		return svc.listDynamicFieldsFromShards(ctx, req)
	}

	if svc.fullnodePool == nil {
		log.Error().Msg("Fullnode pool not available")
		return nil, utils.NewProtoInternalError("fullnode pool not available")
	}

	resp, err := svc.fullnodePool.ListDynamicFields(ctx, req)
	if err != nil {
		log.Error().
			Err(err).
			Str("parent", req.GetParent()).
			Msg("Failed to query dynamic fields")
		return nil, utils.NewProtoInternalError("failed to query dynamic fields")
	}

	if req.ReadMask != nil && len(resp.DynamicFields) > 0 {
		for i, field := range resp.DynamicFields {
			resp.DynamicFields[i] = utils.ApplyFieldMaskToDynamicField(field, req.ReadMask)
		}
	}

	log.Debug().
		Str("parent", req.GetParent()).
		Int("fields_count", len(resp.DynamicFields)).
		Bool("has_next_page", len(resp.NextPageToken) > 0).
		Msg("ListDynamicFields completed")

	return resp, nil
}

func (svc *StateService) listDynamicFieldsFromShards(ctx context.Context, req *pb.ListDynamicFieldsRequest) (*pb.ListDynamicFieldsResponse, error) {
	parent := req.GetParent()

	dealerResp, err := svc.dealerSvc.QueryObjectFromShard(ctx, parent, "sui_getDynamicFields")
	if err != nil {
		log.Error().Err(err).Str("parent", parent).Msg("Failed to query dynamic fields from shard")
		return nil, utils.NewProtoInternalError("failed to query shard")
	}

	if dealerResp.Error != nil {
		log.Error().
			Str("parent", parent).
			Str("error", dealerResp.Error.Message).
			Msg("Shard returned error for dynamic fields")
		return nil, utils.NewProtoInternalError(dealerResp.Error.Message)
	}

	resultBytes, err := json.Marshal(dealerResp.Result)
	if err != nil {
		log.Error().Err(err).Msg("Failed to marshal dynamic fields result")
		return nil, utils.NewProtoInternalError("failed to process result")
	}

	var fields []*pb.DynamicField
	if err := json.Unmarshal(resultBytes, &fields); err != nil {
		log.Error().Err(err).Msg("Failed to unmarshal dynamic fields")
		return nil, utils.NewProtoInternalError("failed to parse fields")
	}

	if req.ReadMask != nil && len(fields) > 0 {
		for i, field := range fields {
			fields[i] = utils.ApplyFieldMaskToDynamicField(field, req.ReadMask)
		}
	}

	log.Debug().
		Str("parent", parent).
		Int("fields_count", len(fields)).
		Msg("ListDynamicFields from shard completed")

	return &pb.ListDynamicFieldsResponse{
		DynamicFields: fields,
	}, nil
}
