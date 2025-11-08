package services

import (
	"context"
	"os"
	"strings"
	"sync/atomic"
	"time"

	commonCtx "github.com/alphabatem/common/context"
	pb "github.com/hxuan190/guppy_rpc/proto/sui/rpc/v2"
	"github.com/hxuan190/guppy_rpc/utils"
	"github.com/rs/zerolog/log"
)

type TransactionExecutionService struct {
	commonCtx.DefaultService
	pb.UnimplementedTransactionExecutionServiceServer
	fullnodePool *FullnodePool
	chainID      string
	chainName    string

	executeCount    atomic.Uint64
	simulateCount   atomic.Uint64
	executeSuccess  atomic.Uint64
	simulateSuccess atomic.Uint64
	executeErrors   atomic.Uint64
	simulateErrors  atomic.Uint64
	totalLatencyMs  atomic.Uint64
}

const TRANSACTION_EXECUTION_SVC = "transaction_execution_svc"

func (svc *TransactionExecutionService) Id() string {
	return TRANSACTION_EXECUTION_SVC
}

func (svc *TransactionExecutionService) Configure(ctx *commonCtx.Context) error {
	svc.chainID = os.Getenv("CHAIN_ID")
	if svc.chainID == "" {
		svc.chainID = "unknown"
	}

	svc.chainName = os.Getenv("CHAIN_NAME")
	if svc.chainName == "" {
		svc.chainName = "mainnet"
	}

	return svc.DefaultService.Configure(ctx)
}

func (svc *TransactionExecutionService) Start() error {
	svc.initializeFullnodePool()

	log.Info().
		Str("chain_id", svc.chainID).
		Str("chain_name", svc.chainName).
		Msg("TransactionExecutionService started")
	return nil
}

func (svc *TransactionExecutionService) initializeFullnodePool() {
	poolConfig := DefaultFullnodePoolConfig()
	if endpoints := os.Getenv("FULLNODE_ENDPOINTS"); endpoints != "" {
		poolConfig.Endpoints = strings.Split(strings.TrimSpace(endpoints), ",")
		for i := range poolConfig.Endpoints {
			poolConfig.Endpoints[i] = strings.TrimSpace(poolConfig.Endpoints[i])
		}
	}

	pool, err := NewFullnodePool(poolConfig)
	if err != nil {
		log.Error().Err(err).Msg("Failed to initialize fullnode pool for TransactionExecutionService")
	} else {
		svc.fullnodePool = pool
		log.Info().
			Int("endpoints", len(poolConfig.Endpoints)).
			Msg("Fullnode pool initialized for TransactionExecutionService")
	}
}

func (svc *TransactionExecutionService) Shutdown() {
	if svc.fullnodePool != nil {
		svc.fullnodePool.Close()
	}
}

func (svc *TransactionExecutionService) ExecuteTransaction(ctx context.Context, req *pb.ExecuteTransactionRequest) (*pb.ExecuteTransactionResponse, error) {
	svc.executeCount.Add(1)
	startTime := time.Now()

	if err := utils.ValidateExecuteTransactionRequest(req); err != nil {
		svc.executeErrors.Add(1)
		return nil, utils.NewInvalidArgumentError("request", err.Error())
	}

	if svc.fullnodePool == nil {
		svc.executeErrors.Add(1)
		return nil, utils.NewProtoInternalError("fullnode pool not available")
	}

	resp, err := svc.fullnodePool.ExecuteTransaction(ctx, req)

	duration := time.Since(startTime)
	svc.totalLatencyMs.Add(uint64(duration.Milliseconds()))

	if err != nil {
		svc.executeErrors.Add(1)
		log.Error().
			Err(err).
			Dur("duration", duration).
			Msg("ExecuteTransaction failed")
		return nil, err
	}

	svc.executeSuccess.Add(1)

	if req.ReadMask != nil && resp.Transaction != nil {
		resp.Transaction = utils.ApplyFieldMaskToExecutedTransaction(resp.Transaction, req.ReadMask)
	}

	log.Debug().
		Dur("duration", duration).
		Msg("ExecuteTransaction success")

	return resp, nil
}

func (svc *TransactionExecutionService) SimulateTransaction(ctx context.Context, req *pb.SimulateTransactionRequest) (*pb.SimulateTransactionResponse, error) {
	svc.simulateCount.Add(1)
	startTime := time.Now()

	if err := utils.ValidateSimulateTransactionRequest(req); err != nil {
		svc.simulateErrors.Add(1)
		return nil, utils.NewInvalidArgumentError("request", err.Error())
	}

	if svc.fullnodePool == nil {
		svc.simulateErrors.Add(1)
		return nil, utils.NewProtoInternalError("fullnode pool not available")
	}

	resp, err := svc.fullnodePool.SimulateTransaction(ctx, req)

	duration := time.Since(startTime)
	svc.totalLatencyMs.Add(uint64(duration.Milliseconds()))

	if err != nil {
		svc.simulateErrors.Add(1)
		log.Error().
			Err(err).
			Dur("duration", duration).
			Msg("SimulateTransaction failed")
		return nil, err
	}

	svc.simulateSuccess.Add(1)

	if req.ReadMask != nil && resp.Transaction != nil {
		resp.Transaction = utils.ApplyFieldMaskToExecutedTransaction(resp.Transaction, req.ReadMask)
	}

	log.Debug().
		Dur("duration", duration).
		Msg("SimulateTransaction success")

	return resp, nil
}

func (svc *TransactionExecutionService) GetMetrics() map[string]interface{} {
	executeTotal := svc.executeCount.Load()
	simulateTotal := svc.simulateCount.Load()
	totalRequests := executeTotal + simulateTotal

	var avgLatency uint64
	if totalRequests > 0 {
		avgLatency = svc.totalLatencyMs.Load() / totalRequests
	}

	return map[string]interface{}{
		"execute_count":    executeTotal,
		"execute_success":  svc.executeSuccess.Load(),
		"execute_errors":   svc.executeErrors.Load(),
		"simulate_count":   simulateTotal,
		"simulate_success": svc.simulateSuccess.Load(),
		"simulate_errors":  svc.simulateErrors.Load(),
		"total_requests":   totalRequests,
		"avg_latency_ms":   avgLatency,
		"success_rate": func() float64 {
			if totalRequests == 0 {
				return 0
			}
			successTotal := svc.executeSuccess.Load() + svc.simulateSuccess.Load()
			return float64(successTotal) / float64(totalRequests) * 100
		}(),
	}
}
