package node_services

import (
	"fmt"
	"net"
	"sync/atomic"

	pb "github.com/hxuan190/guppy_rpc/proto/shard/v1"
	"github.com/rs/zerolog/log"
	"google.golang.org/grpc"
)

// BackendService provides gRPC services for shard node queries
// TODO Phase 4: Implement official Sui gRPC v2 services
// - LedgerService (GetObject, BatchGetObjects, GetTransaction, GetCheckpoint)
// - StateService (ListOwnedObjects, GetBalance, ListBalances, GetCoinInfo)
// See: docs/ai/planning/official-grpc-migration.md
type BackendService struct {
	pebbleSvc *PebbleService
	indexSvc  *TypeIndexService
	txStore   *TransactionStore
	holderSvc *HolderIndexService
	server    *grpc.Server
	port      string

	started atomic.Bool
	closed  atomic.Bool

	requestCount  atomic.Uint64
	responseCount atomic.Uint64
	errorCount    atomic.Uint64
}

func NewBackendService(pebbleSvc *PebbleService, indexSvc *TypeIndexService, txStore *TransactionStore, holderSvc *HolderIndexService, port string) *BackendService {
	return &BackendService{
		pebbleSvc: pebbleSvc,
		indexSvc:  indexSvc,
		txStore:   txStore,
		holderSvc: holderSvc,
		port:      port,
	}
}

func (s *BackendService) Start() error {
	if s.started.Load() {
		return nil
	}

	lis, err := net.Listen("tcp", s.port)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", s.port, err)
	}

	s.server = grpc.NewServer(
		grpc.MaxRecvMsgSize(100*1024*1024),
		grpc.MaxSendMsgSize(100*1024*1024),
	)

	dealerHandler := NewDealerGRPCHandler(s.pebbleSvc, s.indexSvc, s.txStore, s.holderSvc)
	pb.RegisterDealerServiceServer(s.server, dealerHandler)

	log.Info().Str("address", s.port).Msg("BackendService gRPC server starting")

	go func() {
		if err := s.server.Serve(lis); err != nil {
			log.Error().Err(err).Msg("gRPC server failed")
		}
	}()

	s.started.Store(true)
	return nil
}

func (s *BackendService) Shutdown() error {
	if s.closed.Load() {
		return nil
	}

	if s.server != nil {
		s.server.GracefulStop()
	}

	s.closed.Store(true)
	log.Info().Msg("BackendService shut down")
	return nil
}

func (s *BackendService) GetStats() map[string]uint64 {
	return map[string]uint64{
		"request_count":  s.requestCount.Load(),
		"response_count": s.responseCount.Load(),
		"error_count":    s.errorCount.Load(),
	}
}

func (s *BackendService) IsStarted() bool {
	return s.started.Load()
}

func (s *BackendService) IsClosed() bool {
	return s.closed.Load()
}

// TODO Phase 4.2: Implement LedgerService methods
// - GetServiceInfo
// - GetObject
// - BatchGetObjects
// - GetTransaction
// - BatchGetTransactions
// - GetCheckpoint
// - GetEpoch

// TODO Phase 4.3: Implement StateService methods
// - ListOwnedObjects
// - GetBalance
// - ListBalances
// - GetCoinInfo
// - ListDynamicFields

// Placeholder error for unimplemented methods
var ErrNotImplemented = fmt.Errorf("service not yet implemented - see Phase 4 migration plan")
