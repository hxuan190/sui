package node_services

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/hxuan190/guppy_rpc/dto"
	pb "github.com/hxuan190/guppy_rpc/proto/shard/v1"
	"github.com/rs/zerolog/log"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type DealerGRPCHandler struct {
	pb.UnimplementedDealerServiceServer
	pebbleSvc *PebbleService
	indexSvc  *TypeIndexService
	txStore   *TransactionStore
	holderSvc *HolderIndexService
}

func NewDealerGRPCHandler(pebbleSvc *PebbleService, indexSvc *TypeIndexService, txStore *TransactionStore, holderSvc *HolderIndexService) *DealerGRPCHandler {
	return &DealerGRPCHandler{
		pebbleSvc: pebbleSvc,
		indexSvc:  indexSvc,
		txStore:   txStore,
		holderSvc: holderSvc,
	}
}

func (h *DealerGRPCHandler) RouteRequest(ctx context.Context, req *pb.DealerRequest) (*pb.DealerResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is nil")
	}

	startTime := time.Now()
	resp := &pb.DealerResponse{
		Id: req.Id,
	}

	switch req.Method {
	case "sui_getObject":
		result, err := h.handleGetObject(ctx, req.Params)
		if err != nil {
			resp.Error = &pb.ErrorInfo{
				Code:    "INTERNAL_ERROR",
				Message: err.Error(),
			}
			return resp, nil
		}
		resp.Result = result

	case "sui_multiGetObjects":
		result, err := h.handleMultiGetObjects(ctx, req.Params)
		if err != nil {
			resp.Error = &pb.ErrorInfo{
				Code:    "INTERNAL_ERROR",
				Message: err.Error(),
			}
			return resp, nil
		}
		resp.Result = result

	case "sui_getObjectsByType":
		result, err := h.handleGetObjectsByType(ctx, req.Params)
		if err != nil {
			resp.Error = &pb.ErrorInfo{
				Code:    "INTERNAL_ERROR",
				Message: err.Error(),
			}
			return resp, nil
		}
		resp.Result = result

	case "sui_getTransaction":
		result, err := h.handleGetTransaction(ctx, req.Params)
		if err != nil {
			resp.Error = &pb.ErrorInfo{
				Code:    "NOT_FOUND",
				Message: err.Error(),
			}
			return resp, nil
		}
		resp.Result = result

	case "sui_getOwnedObjects":
		result, err := h.handleGetOwnedObjects(ctx, req.Params)
		if err != nil {
			resp.Error = &pb.ErrorInfo{
				Code:    "INTERNAL_ERROR",
				Message: err.Error(),
			}
			return resp, nil
		}
		resp.Result = result

	case "sui_getBalance":
		result, err := h.handleGetBalance(ctx, req.Params)
		if err != nil {
			resp.Error = &pb.ErrorInfo{
				Code:    "INTERNAL_ERROR",
				Message: err.Error(),
			}
			return resp, nil
		}
		resp.Result = result

	case "sui_getBalances":
		result, err := h.handleGetBalances(ctx, req.Params)
		if err != nil {
			resp.Error = &pb.ErrorInfo{
				Code:    "INTERNAL_ERROR",
				Message: err.Error(),
			}
			return resp, nil
		}
		resp.Result = result

	case "sui_getDynamicFields":
		result, err := h.handleGetDynamicFields(ctx, req.Params)
		if err != nil {
			resp.Error = &pb.ErrorInfo{
				Code:    "INTERNAL_ERROR",
				Message: err.Error(),
			}
			return resp, nil
		}
		resp.Result = result

	case "health_check":
		result, _ := sonic.Marshal(map[string]interface{}{
			"status":    "healthy",
			"timestamp": time.Now().Unix(),
		})
		resp.Result = result

	default:
		resp.Error = &pb.ErrorInfo{
			Code:    "METHOD_NOT_FOUND",
			Message: fmt.Sprintf("method %s not supported", req.Method),
		}
	}

	resp.DurationMs = time.Since(startTime).Milliseconds()
	return resp, nil
}

func (h *DealerGRPCHandler) MultiShardRequest(ctx context.Context, req *pb.MultiShardRequestMsg) (*pb.AggregatedResponse, error) {
	return nil, status.Error(codes.Unimplemented, "MultiShardRequest not implemented on shard nodes")
}

func (h *DealerGRPCHandler) BroadcastRequest(ctx context.Context, req *pb.DealerRequest) (*pb.AggregatedResponse, error) {
	return nil, status.Error(codes.Unimplemented, "BroadcastRequest not implemented on shard nodes")
}

func (h *DealerGRPCHandler) BroadcastRequestStream(req *pb.DealerRequest, stream pb.DealerService_BroadcastRequestStreamServer) error {
	return status.Error(codes.Unimplemented, "BroadcastRequestStream not implemented on shard nodes")
}

func (h *DealerGRPCHandler) HealthCheck(ctx context.Context, req *pb.HealthCheckRequest) (*pb.HealthCheckResponse, error) {
	return &pb.HealthCheckResponse{
		Healthy:   true,
		ShardId:   req.ShardId,
		Timestamp: time.Now().Unix(),
	}, nil
}

func (h *DealerGRPCHandler) handleGetObject(ctx context.Context, params []string) ([]byte, error) {
	if len(params) == 0 {
		return nil, fmt.Errorf("object_id required")
	}

	objectID := params[0]
	data, err := h.pebbleSvc.Get([]byte(objectID))
	if err != nil {
		return nil, fmt.Errorf("object not found: %w", err)
	}

	var obj dto.SuiObject
	if err := sonic.Unmarshal(data, &obj); err != nil {
		return nil, fmt.Errorf("failed to unmarshal object: %w", err)
	}

	return sonic.Marshal(obj)
}

func (h *DealerGRPCHandler) handleMultiGetObjects(ctx context.Context, params []string) ([]byte, error) {
	if len(params) == 0 {
		return sonic.Marshal([]interface{}{})
	}

	results := make([]interface{}, 0, len(params))
	for _, objectID := range params {
		data, err := h.pebbleSvc.Get([]byte(objectID))
		if err != nil {
			log.Debug().Err(err).Str("object_id", objectID).Msg("Object not found")
			continue
		}

		var obj dto.SuiObject
		if err := sonic.Unmarshal(data, &obj); err != nil {
			log.Warn().Err(err).Str("object_id", objectID).Msg("Failed to unmarshal object")
			continue
		}

		results = append(results, obj)
	}

	return sonic.Marshal(results)
}

func (h *DealerGRPCHandler) handleGetObjectsByType(ctx context.Context, params []string) ([]byte, error) {
	if len(params) == 0 {
		return nil, fmt.Errorf("type required")
	}

	objectType := params[0]
	limit := 100
	if len(params) > 1 {
		fmt.Sscanf(params[1], "%d", &limit)
	}

	objectIDs, err := h.indexSvc.QueryByTypeWithLimit(ctx, objectType, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query by type: %w", err)
	}

	results := make([]interface{}, 0, len(objectIDs))
	for _, objectID := range objectIDs {
		data, err := h.pebbleSvc.Get(objectID)
		if err != nil {
			continue
		}

		var obj dto.SuiObject
		if err := sonic.Unmarshal(data, &obj); err != nil {
			continue
		}

		results = append(results, obj)
	}

	return sonic.Marshal(results)
}

func (h *DealerGRPCHandler) handleGetTransaction(ctx context.Context, params []string) ([]byte, error) {
	if len(params) == 0 {
		return nil, fmt.Errorf("digest required")
	}

	if h.txStore == nil {
		return nil, fmt.Errorf("transaction not found")
	}

	digest := params[0]
	tx, err := h.txStore.Get(ctx, digest)
	if err != nil || tx == nil {
		return nil, fmt.Errorf("transaction not found")
	}

	return sonic.Marshal(tx)
}

func (h *DealerGRPCHandler) handleGetOwnedObjects(ctx context.Context, params []string) ([]byte, error) {
	if len(params) == 0 {
		return nil, fmt.Errorf("owner address required")
	}

	owner := params[0]
	prefix := []byte("obj:")

	iter, err := h.pebbleSvc.db.NewIter(nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create iterator: %w", err)
	}
	defer iter.Close()

	var objects []*dto.SuiObject
	for iter.First(); iter.Valid(); iter.Next() {
		key := iter.Key()
		if !bytes.HasPrefix(key, prefix) {
			continue
		}

		data := iter.Value()
		var obj dto.SuiObject
		if err := sonic.Unmarshal(data, &obj); err != nil {
			continue
		}

		if obj.Data != nil && obj.Data.Owner.IsAddressOwner() && obj.Data.Owner.GetAddress() == owner {
			objects = append(objects, &obj)
		}
	}

	return sonic.Marshal(objects)
}

func (h *DealerGRPCHandler) handleGetBalance(ctx context.Context, params []string) ([]byte, error) {
	if len(params) < 2 {
		return nil, fmt.Errorf("owner and coin_type required")
	}

	owner := params[0]
	coinType := params[1]

	if h.holderSvc == nil {
		return sonic.Marshal(map[string]interface{}{
			"coinType":     coinType,
			"balance":      "0",
			"totalBalance": "0",
		})
	}

	balance, err := h.holderSvc.GetHolderBalance(ctx, owner, coinType)
	if err != nil {
		if err == ErrKeyNotFound {
			return sonic.Marshal(map[string]interface{}{
				"coinType":     coinType,
				"balance":      "0",
				"totalBalance": "0",
			})
		}
		return nil, fmt.Errorf("failed to get balance: %w", err)
	}

	return sonic.Marshal(map[string]interface{}{
		"coinType":     coinType,
		"balance":      fmt.Sprintf("%d", balance.TotalBalance),
		"totalBalance": fmt.Sprintf("%d", balance.TotalBalance),
	})
}

func (h *DealerGRPCHandler) handleGetBalances(ctx context.Context, params []string) ([]byte, error) {
	if len(params) == 0 {
		return nil, fmt.Errorf("owner address required")
	}

	owner := params[0]

	if h.holderSvc == nil {
		return sonic.Marshal([]interface{}{})
	}

	prefix := []byte(HolderBalancePrefix)
	iter, err := h.holderSvc.db.NewIter(nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create iterator: %w", err)
	}
	defer iter.Close()

	balances := make([]map[string]interface{}, 0)
	for iter.First(); iter.Valid(); iter.Next() {
		key := iter.Key()
		if !bytes.HasPrefix(key, prefix) {
			continue
		}

		keyStr := string(key)
		parts := strings.Split(keyStr, ":")
		if len(parts) < 3 {
			continue
		}

		coinType := parts[1]
		holderAddr := parts[2]

		if holderAddr != owner {
			continue
		}

		value := iter.Value()
		totalBalance, numCoins := h.holderSvc.decodeHolderBalance(value)

		balances = append(balances, map[string]interface{}{
			"coinType":     coinType,
			"balance":      fmt.Sprintf("%d", totalBalance),
			"totalBalance": fmt.Sprintf("%d", totalBalance),
			"numCoins":     numCoins,
		})
	}

	return sonic.Marshal(balances)
}

func (h *DealerGRPCHandler) handleGetDynamicFields(ctx context.Context, params []string) ([]byte, error) {
	if len(params) == 0 {
		return nil, fmt.Errorf("parent object id required")
	}

	parentID := params[0]
	prefix := []byte("df:" + parentID + ":")

	iter, err := h.pebbleSvc.db.NewIter(nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create iterator: %w", err)
	}
	defer iter.Close()

	var fields []map[string]interface{}
	for iter.First(); iter.Valid(); iter.Next() {
		key := iter.Key()
		if !bytes.HasPrefix(key, prefix) {
			continue
		}

		data := iter.Value()
		var field map[string]interface{}
		if err := sonic.Unmarshal(data, &field); err != nil {
			continue
		}

		fields = append(fields, field)
	}

	return sonic.Marshal(fields)
}
