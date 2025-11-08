package services

import (
	"context"
	"fmt"
	"net"
	"os"
	"time"

	appContext "github.com/alphabatem/common/context"
	"github.com/bytedance/sonic"
	"github.com/hxuan190/guppy_rpc/dto"
	pb "github.com/hxuan190/guppy_rpc/proto/sui/rpc/v2"
	"github.com/hxuan190/guppy_rpc/utils"
	"github.com/rs/zerolog/log"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const SUI_GRPC_SVC = "sui_grpc_svc"

type SuiGRPCService struct {
	appContext.DefaultService
	pb.UnimplementedLedgerServiceServer

	server          *grpc.Server
	port            string
	dealerSvc       *DealerService
	checkpointSvc   *CheckpointService
	ledgerSvc       *LedgerService
	stateSvc        *StateService
	txExecSvc       *TransactionExecutionService
	apiKeySvc       *ApiKeyService
	bandwidthSvc    *BandwidthService
	subscriptionSvc *SubscriptionService
	movePackageSvc  *MovePackageService
	nameSvc         *NameService
	sigVerifySvc    *SignatureVerificationService
	healthSvc       *HealthService
	metricsSvc      *MetricsService
	mustAuth        bool
}

func (svc *SuiGRPCService) Id() string {
	return SUI_GRPC_SVC
}

func (svc *SuiGRPCService) Configure(ctx *appContext.Context) error {
	svc.port = os.Getenv("GRPC_PORT")
	if svc.port == "" {
		svc.port = "50051"
	}
	svc.mustAuth = os.Getenv("GRPC_REQUIRE_AUTH") == "true"
	return svc.DefaultService.Configure(ctx)
}

func (svc *SuiGRPCService) Start() error {
	svc.dealerSvc = svc.Service(DEALER_SVC).(*DealerService)
	svc.checkpointSvc = svc.Service(CHECKPOINT_SVC).(*CheckpointService)
	svc.ledgerSvc = svc.Service(LEDGER_SVC).(*LedgerService)
	svc.stateSvc = svc.Service(STATE_SVC).(*StateService)
	svc.txExecSvc = svc.Service(TRANSACTION_EXECUTION_SVC).(*TransactionExecutionService)
	svc.apiKeySvc = svc.Service(API_KEY_SVC).(*ApiKeyService)
	svc.bandwidthSvc = svc.Service(BANDWIDTH_SVC).(*BandwidthService)
	svc.subscriptionSvc = svc.Service(SUBSCRIPTION_SVC).(*SubscriptionService)
	svc.healthSvc = svc.Service(HEALTH_SERVICE_SVC).(*HealthService)
	svc.metricsSvc = svc.Service(METRICS_SERVICE_SVC).(*MetricsService)
	svc.movePackageSvc = svc.Service(MOVE_PACKAGE_SVC).(*MovePackageService)
	svc.nameSvc = svc.Service(NAME_SERVICE_SVC).(*NameService)
	svc.sigVerifySvc = svc.Service(SIGNATURE_VERIFICATION_SVC).(*SignatureVerificationService)

	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", svc.port))
	if err != nil {
		return fmt.Errorf("failed to listen: %v", err)
	}

	svc.server = grpc.NewServer(
		grpc.UnaryInterceptor(svc.authInterceptor),
	)
	pb.RegisterLedgerServiceServer(svc.server, svc.ledgerSvc)

	pb.RegisterStateServiceServer(svc.server, svc.stateSvc)

	pb.RegisterTransactionExecutionServiceServer(svc.server, svc.txExecSvc)

	pb.RegisterSubscriptionServiceServer(svc.server, svc.subscriptionSvc)

	pb.RegisterMovePackageServiceServer(svc.server, svc.movePackageSvc)

	pb.RegisterNameServiceServer(svc.server, svc.nameSvc)

	pb.RegisterSignatureVerificationServiceServer(svc.server, svc.sigVerifySvc)

	log.Info().
		Msgf("Sui gRPC Listening on port: %s (auth=%v)", svc.port, svc.mustAuth)

	go func() {
		if err := svc.server.Serve(lis); err != nil {
			log.Error().Err(err).Msg("gRPC server failed")
		}
	}()

	return nil
}

func (svc *SuiGRPCService) Shutdown() {
	if svc.server != nil {
		log.Info().Msg("Shutting down Sui gRPC server")
		svc.server.GracefulStop()
	}
}

func (svc *SuiGRPCService) GetServiceInfo(ctx context.Context, req *pb.GetServiceInfoRequest) (*pb.GetServiceInfoResponse, error) {
	checkpoint, err := svc.checkpointSvc.GetLatestCheckpoint(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	chainID := "mainnet"
	chain := "mainnet"
	server := "lazycat-rpc-shard/v1.0.0"

	return &pb.GetServiceInfoResponse{
		ChainId:          &chainID,
		Chain:            &chain,
		Epoch:            &checkpoint.EpochID,
		CheckpointHeight: &checkpoint.SequenceNumber,
		Server:           &server,
	}, nil
}

func (svc *SuiGRPCService) GetObject(ctx context.Context, req *pb.GetObjectRequest) (*pb.GetObjectResponse, error) {
	if req.ObjectId == nil || *req.ObjectId == "" {
		return nil, status.Error(codes.InvalidArgument, "object_id is required")
	}

	objectID := *req.ObjectId
	if _, err := utils.ExtractHexPrefix(objectID); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid object_id format")
	}

	dealerReq := &dto.DealerRequest{
		ID:     fmt.Sprintf("grpc-%s", objectID),
		Method: "sui_getObject",
		Params: []string{objectID},
	}

	dealerResp, err := svc.dealerSvc.RouteRequest(ctx, dealerReq)
	if err != nil {
		log.Error().Err(err).Str("object_id", objectID).Msg("GetObject failed")
		return nil, status.Error(codes.Internal, err.Error())
	}

	if dealerResp.Error != nil {
		return nil, status.Error(codes.NotFound, dealerResp.Error.Message)
	}

	suiObj, err := svc.convertToProtoObject(dealerResp.Result)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &pb.GetObjectResponse{
		Object: suiObj,
	}, nil
}

func (svc *SuiGRPCService) BatchGetObjects(ctx context.Context, req *pb.BatchGetObjectsRequest) (*pb.BatchGetObjectsResponse, error) {
	if len(req.Requests) == 0 {
		return nil, status.Error(codes.InvalidArgument, "requests cannot be empty")
	}

	objectIDs := make([]string, 0, len(req.Requests))
	for _, r := range req.Requests {
		if r.ObjectId == nil || *r.ObjectId == "" {
			continue
		}
		objectIDs = append(objectIDs, *r.ObjectId)
	}

	if len(objectIDs) == 0 {
		return &pb.BatchGetObjectsResponse{Objects: []*pb.GetObjectResult{}}, nil
	}

	multiReq := &dto.MultiShardRequest{
		ID:        "grpc-batch",
		Method:    "sui_multiGetObjects",
		ObjectIDs: objectIDs,
	}

	aggResp, err := svc.dealerSvc.MultiShardRequest(ctx, multiReq)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	results := make([]*pb.GetObjectResult, 0, len(aggResp.Results))
	for _, result := range aggResp.Results {
		obj, err := svc.convertToProtoObject(result)
		if err != nil {
			st := status.New(codes.Internal, err.Error())
			results = append(results, &pb.GetObjectResult{
				Result: &pb.GetObjectResult_Error{
					Error: st.Proto(),
				},
			})
			continue
		}

		results = append(results, &pb.GetObjectResult{
			Result: &pb.GetObjectResult_Object{
				Object: obj,
			},
		})
	}

	return &pb.BatchGetObjectsResponse{
		Objects: results,
	}, nil
}

func (svc *SuiGRPCService) GetTransaction(ctx context.Context, req *pb.GetTransactionRequest) (*pb.GetTransactionResponse, error) {
	return nil, status.Error(codes.Unimplemented, "GetTransaction not implemented yet")
}

func (svc *SuiGRPCService) BatchGetTransactions(ctx context.Context, req *pb.BatchGetTransactionsRequest) (*pb.BatchGetTransactionsResponse, error) {
	return nil, status.Error(codes.Unimplemented, "BatchGetTransactions not implemented yet")
}

func (svc *SuiGRPCService) GetCheckpoint(ctx context.Context, req *pb.GetCheckpointRequest) (*pb.GetCheckpointResponse, error) {
	return nil, status.Error(codes.Unimplemented, "GetCheckpoint not implemented yet")
}

func (svc *SuiGRPCService) GetEpoch(ctx context.Context, req *pb.GetEpochRequest) (*pb.GetEpochResponse, error) {
	return nil, status.Error(codes.Unimplemented, "GetEpoch not implemented yet")
}

func (svc *SuiGRPCService) convertToProtoObject(result interface{}) (*pb.Object, error) {
	if result == nil {
		return nil, nil
	}

	jsonBytes, err := sonic.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal result: %w", err)
	}

	var suiObj dto.SuiObject
	if err := sonic.Unmarshal(jsonBytes, &suiObj); err != nil {
		return nil, fmt.Errorf("failed to unmarshal to SuiObject: %w", err)
	}

	if suiObj.Data == nil {
		return nil, nil
	}

	obj := &pb.Object{}

	if suiObj.Data.ObjectID != "" {
		obj.ObjectId = &suiObj.Data.ObjectID
	}

	if suiObj.Data.Version > 0 {
		obj.Version = &suiObj.Data.Version
	}

	if suiObj.Data.Digest != "" {
		obj.Digest = &suiObj.Data.Digest
	}

	if suiObj.Data.Type != "" {
		obj.ObjectType = &suiObj.Data.Type
	}

	owner := svc.convertOwner(suiObj.Data.Owner)
	obj.Owner = owner

	return obj, nil
}

func (svc *SuiGRPCService) convertOwner(owner dto.Owner) *pb.Owner {
	pbOwner := &pb.Owner{}

	switch owner.Type {
	case dto.OwnerTypeAddress:
		kind := pb.Owner_ADDRESS
		pbOwner.Kind = &kind
		pbOwner.Address = &owner.Address
	case dto.OwnerTypeObject:
		kind := pb.Owner_OBJECT
		pbOwner.Kind = &kind
		pbOwner.Address = &owner.ObjectID
	case dto.OwnerTypeShared:
		kind := pb.Owner_SHARED
		pbOwner.Kind = &kind
		pbOwner.Version = &owner.Version
	case dto.OwnerTypeImmutable:
		kind := pb.Owner_IMMUTABLE
		pbOwner.Kind = &kind
	}

	return pbOwner
}

func (svc *SuiGRPCService) authInterceptor(
	ctx context.Context,
	req interface{},
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (interface{}, error) {
	startTime := time.Now()

	apiKey, err := svc.extractAPIKey(ctx)
	if err != nil {
		if svc.mustAuth {
			log.Warn().Err(err).Str("method", info.FullMethod).Msg("gRPC auth failed")
			return nil, status.Error(codes.Unauthenticated, "missing or invalid API key")
		}
	}

	if apiKey != "" {
		key, err := svc.apiKeySvc.Show(apiKey)
		if err != nil {
			log.Warn().Err(err).Str("api_key", apiKey).Msg("Invalid API key")
			return nil, status.Error(codes.Unauthenticated, "invalid API key")
		}

		if svc.apiKeySvc.IsRateLimited(key.Key, key.RateLimit) {
			log.Warn().Str("api_key", apiKey).Str("method", info.FullMethod).Msg("Rate limited")
			return nil, status.Error(codes.ResourceExhausted, "rate limit exceeded")
		}

		log.Debug().Str("api_key", apiKey).Str("method", info.FullMethod).Msg("gRPC auth successful")
	}

	resp, err := handler(ctx, req)

	duration := time.Since(startTime)
	latencyMs := uint64(duration.Milliseconds())
	respSize := int64(0)
	if resp != nil {
		if data, jsonErr := sonic.Marshal(resp); jsonErr == nil {
			respSize = int64(len(data))
		}
	}

	if apiKey != "" {
		svc.bandwidthSvc.TrackRequest(apiKey, info.FullMethod, respSize)
	}

	if svc.metricsSvc != nil {
		svc.metricsSvc.RecordRequest(info.FullMethod, latencyMs, err == nil)
	}

	log.Debug().
		Str("method", info.FullMethod).
		Str("api_key", apiKey).
		Int64("response_size", respSize).
		Dur("duration", duration).
		Bool("error", err != nil).
		Msg("gRPC request")

	return resp, err
}

func (svc *SuiGRPCService) extractAPIKey(ctx context.Context) (string, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return "", fmt.Errorf("missing metadata")
	}

	keys := md.Get("x-api-key")
	if len(keys) == 0 {
		keys = md.Get("authorization")
		if len(keys) == 0 {
			return "", fmt.Errorf("missing api key")
		}
	}

	return keys[0], nil
}
