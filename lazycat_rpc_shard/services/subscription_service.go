package services

import (
	"container/list"
	"context"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"

	appContext "github.com/alphabatem/common/context"
	"github.com/bytedance/sonic"
	"github.com/hxuan190/guppy_rpc/dto"
	"github.com/hxuan190/guppy_rpc/nats"
	pb "github.com/hxuan190/guppy_rpc/proto/sui/rpc/v2"
	natspkg "github.com/nats-io/nats.go"
	"github.com/rs/zerolog/log"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

const (
	SUBSCRIPTION_SVC          = "subscription_svc"
	DEFAULT_BUFFER_SIZE       = 1000
	CHECKPOINT_BUFFER_SIZE    = 1000
	CHECKPOINT_CHANNEL_SIZE   = 100
	CHECKPOINT_POLL_INTERVAL  = 1 * time.Second
	SUBSCRIBER_ID_COUNTER_MAX = 1000000
)

type SubscriptionService struct {
	appContext.DefaultService
	pb.UnimplementedSubscriptionServiceServer

	checkpointSvc *CheckpointService
	ledgerSvc     *LedgerService
	natsClient    *nats.Client
	natsSub       *natspkg.Subscription

	checkpointBuffer *CheckpointBuffer
	subscribers      map[string]*CheckpointSubscriber
	subscribersMu    sync.RWMutex
	checkpointChan   chan *dto.CheckpointResponse
	stopBroadcaster  chan struct{}

	subscriberCounter   atomic.Uint64
	activeSubscriptions atomic.Int64
	totalSubscriptions  atomic.Uint64
	messagesStreamed    atomic.Uint64
	broadcastErrors     atomic.Uint64
	natsMessages        atomic.Uint64
	natsErrors          atomic.Uint64
	useNATS             bool
}

type CheckpointBuffer struct {
	checkpoints *list.List
	bySequence  map[uint64]*list.Element
	mu          sync.RWMutex
	maxSize     int
	oldest      uint64
	newest      uint64
}

type CheckpointSubscriber struct {
	id         string
	stream     pb.SubscriptionService_SubscribeCheckpointsServer
	readMask   []string
	lastCursor uint64
	ctx        context.Context
	cancel     context.CancelFunc
	active     atomic.Bool
}

func (svc *SubscriptionService) Id() string {
	return SUBSCRIPTION_SVC
}

func (svc *SubscriptionService) Configure(ctx *appContext.Context) error {
	svc.checkpointBuffer = NewCheckpointBuffer(CHECKPOINT_BUFFER_SIZE)
	svc.subscribers = make(map[string]*CheckpointSubscriber)
	svc.checkpointChan = make(chan *dto.CheckpointResponse, CHECKPOINT_CHANNEL_SIZE)
	svc.stopBroadcaster = make(chan struct{})

	if natsURL := os.Getenv("NATS_URL"); natsURL != "" {
		svc.useNATS = true
		log.Info().Str("nats_url", natsURL).Msg("NATS checkpoint streaming enabled")
	}

	return svc.DefaultService.Configure(ctx)
}

func (svc *SubscriptionService) Start() error {
	svc.checkpointSvc = svc.Service(CHECKPOINT_SVC).(*CheckpointService)
	svc.ledgerSvc = svc.Service(LEDGER_SVC).(*LedgerService)

	if svc.useNATS {
		if err := svc.initNATSCheckpointStream(); err != nil {
			log.Warn().Err(err).Msg("Failed to initialize NATS checkpoint stream, falling back to polling")
			svc.useNATS = false
		}
	}

	go svc.checkpointBroadcaster()

	log.Info().Bool("nats_enabled", svc.useNATS).Msg("SubscriptionService started")
	return nil
}

func (svc *SubscriptionService) Shutdown() {
	close(svc.stopBroadcaster)

	if svc.natsSub != nil {
		svc.natsSub.Unsubscribe()
	}
	if svc.natsClient != nil {
		svc.natsClient.Close()
	}

	svc.subscribersMu.Lock()
	for id, sub := range svc.subscribers {
		sub.cancel()
		delete(svc.subscribers, id)
	}
	svc.subscribersMu.Unlock()

	close(svc.checkpointChan)

	log.Info().
		Int64("active_subscriptions", svc.activeSubscriptions.Load()).
		Uint64("total_subscriptions", svc.totalSubscriptions.Load()).
		Uint64("messages_streamed", svc.messagesStreamed.Load()).
		Uint64("broadcast_errors", svc.broadcastErrors.Load()).
		Uint64("nats_messages", svc.natsMessages.Load()).
		Uint64("nats_errors", svc.natsErrors.Load()).
		Msg("SubscriptionService shutting down")
}

func (svc *SubscriptionService) SubscribeCheckpoints(
	req *pb.SubscribeCheckpointsRequest,
	stream pb.SubscriptionService_SubscribeCheckpointsServer,
) error {
	ctx := stream.Context()
	subID := svc.generateSubscriberID()

	subCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	subscriber := &CheckpointSubscriber{
		id:       subID,
		stream:   stream,
		readMask: extractReadMask(req.GetReadMask()),
		ctx:      subCtx,
		cancel:   cancel,
	}
	subscriber.active.Store(true)

	svc.registerSubscriber(subscriber)
	defer svc.unregisterSubscriber(subID)

	svc.totalSubscriptions.Add(1)
	svc.activeSubscriptions.Add(1)
	defer svc.activeSubscriptions.Add(-1)

	log.Info().
		Str("subscriber_id", subID).
		Msg("New checkpoint subscription")

	latestCheckpoint, err := svc.checkpointSvc.GetLatestCheckpoint(ctx)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to get latest checkpoint: %v", err)
	}

	subscriber.lastCursor = latestCheckpoint.SequenceNumber

	if err := svc.sendCheckpoint(subscriber, latestCheckpoint); err != nil {
		return err
	}

	for {
		select {
		case <-subCtx.Done():
			log.Debug().
				Str("subscriber_id", subID).
				Uint64("last_cursor", subscriber.lastCursor).
				Msg("Checkpoint subscription ended")
			return nil

		case checkpoint, ok := <-svc.checkpointChan:
			if !ok {
				log.Info().Str("subscriber_id", subID).Msg("Checkpoint channel closed")
				return nil
			}

			if checkpoint.SequenceNumber > subscriber.lastCursor {
				if err := svc.sendCheckpoint(subscriber, checkpoint); err != nil {
					if status.Code(err) == codes.Canceled || status.Code(err) == codes.Unavailable {
						return nil
					}
					log.Error().
						Err(err).
						Str("subscriber_id", subID).
						Uint64("checkpoint", checkpoint.SequenceNumber).
						Msg("Failed to stream checkpoint")
					return err
				}
				subscriber.lastCursor = checkpoint.SequenceNumber
			}
		}
	}
}

func (svc *SubscriptionService) checkpointBroadcaster() {
	if svc.useNATS {
		log.Info().Msg("Using NATS for checkpoint streaming, polling disabled")
		<-svc.stopBroadcaster
		return
	}

	ticker := time.NewTicker(CHECKPOINT_POLL_INTERVAL)
	defer ticker.Stop()

	var lastSeq uint64

	for {
		select {
		case <-svc.stopBroadcaster:
			log.Info().Msg("Checkpoint broadcaster stopped")
			return

		case <-ticker.C:
			if err := svc.broadcastNewCheckpoints(&lastSeq); err != nil {
				svc.broadcastErrors.Add(1)
				log.Error().Err(err).Msg("Broadcast checkpoint failed")
			}
		}
	}
}

func (svc *SubscriptionService) broadcastNewCheckpoints(lastSeq *uint64) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	latestCheckpoint, err := svc.checkpointSvc.GetLatestCheckpoint(ctx)
	if err != nil {
		return err
	}

	if latestCheckpoint.SequenceNumber <= *lastSeq {
		return nil
	}

	svc.subscribersMu.RLock()
	hasSubscribers := len(svc.subscribers) > 0
	svc.subscribersMu.RUnlock()

	if !hasSubscribers {
		*lastSeq = latestCheckpoint.SequenceNumber
		return nil
	}

	for seq := *lastSeq + 1; seq <= latestCheckpoint.SequenceNumber; seq++ {
		checkpoint, err := svc.fetchCheckpoint(ctx, seq)
		if err != nil {
			log.Warn().Err(err).Uint64("seq", seq).Msg("Failed to fetch checkpoint")
			continue
		}

		svc.checkpointBuffer.Add(checkpoint)

		select {
		case svc.checkpointChan <- checkpoint:
		case <-ctx.Done():
			return ctx.Err()
		default:
			log.Warn().Uint64("seq", seq).Msg("Checkpoint channel full, dropping")
		}
	}

	*lastSeq = latestCheckpoint.SequenceNumber
	return nil
}

func (svc *SubscriptionService) sendCheckpoint(sub *CheckpointSubscriber, checkpoint *dto.CheckpointResponse) error {
	pbCheckpoint, err := svc.convertCheckpointToProto(checkpoint)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to convert checkpoint: %v", err)
	}

	response := &pb.SubscribeCheckpointsResponse{
		Cursor:     &checkpoint.SequenceNumber,
		Checkpoint: pbCheckpoint,
	}

	if len(sub.readMask) > 0 {
		response.Checkpoint = svc.applyFieldMaskToCheckpoint(response.Checkpoint, sub.readMask)
	}

	if err := sub.stream.Send(response); err != nil {
		return status.Errorf(codes.Internal, "failed to send checkpoint: %v", err)
	}

	svc.messagesStreamed.Add(1)
	return nil
}

func (svc *SubscriptionService) fetchCheckpoint(ctx context.Context, sequence uint64) (*dto.CheckpointResponse, error) {
	if cached := svc.checkpointBuffer.Get(sequence); cached != nil {
		return cached, nil
	}

	if svc.ledgerSvc != nil {
		req := &pb.GetCheckpointRequest{
			CheckpointId: &pb.GetCheckpointRequest_SequenceNumber{
				SequenceNumber: sequence,
			},
		}
		resp, err := svc.ledgerSvc.GetCheckpoint(ctx, req)
		if err == nil && resp.Checkpoint != nil {
			checkpoint := &dto.CheckpointResponse{
				SequenceNumber: sequence,
			}
			if resp.Checkpoint.Digest != nil {
				checkpoint.Digest = *resp.Checkpoint.Digest
			}
			if resp.Checkpoint.Summary != nil && resp.Checkpoint.Summary.Timestamp != nil {
				checkpoint.Timestamp = uint64(resp.Checkpoint.Summary.Timestamp.Seconds)
			}
			return checkpoint, nil
		}
	}

	checkpoint := &dto.CheckpointResponse{
		SequenceNumber: sequence,
		Digest:         "",
		Timestamp:      uint64(time.Now().UnixMilli()),
	}
	return checkpoint, nil
}

func (svc *SubscriptionService) convertCheckpointToProto(checkpoint *dto.CheckpointResponse) (*pb.Checkpoint, error) {
	pbCheckpoint := &pb.Checkpoint{}

	if checkpoint.SequenceNumber > 0 {
		pbCheckpoint.SequenceNumber = &checkpoint.SequenceNumber
	}

	if checkpoint.Digest != "" {
		pbCheckpoint.Digest = &checkpoint.Digest
	}

	return pbCheckpoint, nil
}

func (svc *SubscriptionService) convertProtoToCheckpoint(pbCheckpoint *pb.Checkpoint) *dto.CheckpointResponse {
	checkpoint := &dto.CheckpointResponse{}

	if pbCheckpoint.SequenceNumber != nil {
		checkpoint.SequenceNumber = *pbCheckpoint.SequenceNumber
	}

	if pbCheckpoint.Digest != nil {
		checkpoint.Digest = *pbCheckpoint.Digest
	}

	return checkpoint
}

func (svc *SubscriptionService) registerSubscriber(sub *CheckpointSubscriber) {
	svc.subscribersMu.Lock()
	defer svc.subscribersMu.Unlock()
	svc.subscribers[sub.id] = sub
}

func (svc *SubscriptionService) unregisterSubscriber(id string) {
	svc.subscribersMu.Lock()
	defer svc.subscribersMu.Unlock()
	if sub, exists := svc.subscribers[id]; exists {
		sub.active.Store(false)
		delete(svc.subscribers, id)
	}
}

func (svc *SubscriptionService) generateSubscriberID() string {
	counter := svc.subscriberCounter.Add(1)
	return fmt.Sprintf("sub-%d-%d", time.Now().Unix(), counter)
}

func (svc *SubscriptionService) initNATSCheckpointStream() error {
	natsURL := os.Getenv("NATS_URL")
	if natsURL == "" {
		natsURL = natspkg.DefaultURL
	}

	opts := &nats.ClientOptions{
		URL:  natsURL,
		Name: "subscription-service",
		ReconnectHandler: func(nc *natspkg.Conn) {
			log.Info().Msg("NATS reconnected")
		},
		DisconnectHandler: func(nc *natspkg.Conn, err error) {
			if err != nil {
				log.Warn().Err(err).Msg("NATS disconnected")
			}
		},
	}

	client, err := nats.NewClient(opts)
	if err != nil {
		return fmt.Errorf("failed to connect to NATS: %w", err)
	}
	svc.natsClient = client

	if !client.StreamExists(nats.StreamNameCheckpoints) {
		log.Info().Msg("Creating SUI_CHECKPOINTS stream")
		streamCfg := &nats.StreamConfig{
			Name:       nats.StreamNameCheckpoints,
			Subjects:   []string{nats.SubjectPrefixCheckpoints + ".*"},
			Retention:  natspkg.InterestPolicy,
			Storage:    natspkg.FileStorage,
			Replicas:   1,
			MaxAge:     24 * time.Hour,
			MaxBytes:   10 * 1024 * 1024 * 1024,
			MaxMsgSize: 10 * 1024 * 1024,
			Discard:    natspkg.DiscardOld,
		}
		if _, err := client.CreateStream(streamCfg); err != nil {
			return fmt.Errorf("failed to create checkpoint stream: %w", err)
		}
	}

	sub, err := client.Subscribe(nats.SubjectPrefixCheckpoints+".*", svc.handleNATSCheckpoint)
	if err != nil {
		return fmt.Errorf("failed to subscribe to checkpoints: %w", err)
	}
	svc.natsSub = sub

	log.Info().Msg("NATS checkpoint stream initialized")
	return nil
}

func (svc *SubscriptionService) handleNATSCheckpoint(msg *natspkg.Msg) {
	svc.natsMessages.Add(1)

	var checkpoint dto.CheckpointResponse
	if err := sonic.Unmarshal(msg.Data, &checkpoint); err != nil {
		svc.natsErrors.Add(1)
		log.Error().Err(err).Msg("Failed to unmarshal NATS checkpoint")
		msg.Nak()
		return
	}

	svc.checkpointBuffer.Add(&checkpoint)

	select {
	case svc.checkpointChan <- &checkpoint:
		msg.Ack()
	default:
		log.Warn().Uint64("seq", checkpoint.SequenceNumber).Msg("Checkpoint channel full")
		msg.Nak()
	}
}

func (svc *SubscriptionService) GetMetrics() map[string]interface{} {
	oldest, newest, bufferSize := svc.checkpointBuffer.GetStats()

	metrics := map[string]interface{}{
		"active_subscriptions": svc.activeSubscriptions.Load(),
		"total_subscriptions":  svc.totalSubscriptions.Load(),
		"messages_streamed":    svc.messagesStreamed.Load(),
		"broadcast_errors":     svc.broadcastErrors.Load(),
		"buffer_size":          bufferSize,
		"buffer_oldest":        oldest,
		"buffer_newest":        newest,
		"channel_capacity":     CHECKPOINT_CHANNEL_SIZE,
		"nats_enabled":         svc.useNATS,
	}

	if svc.useNATS {
		metrics["nats_messages"] = svc.natsMessages.Load()
		metrics["nats_errors"] = svc.natsErrors.Load()
		if svc.natsClient != nil {
			metrics["nats_connected"] = svc.natsClient.IsConnected()
		}
	}

	return metrics
}

func extractReadMask(fieldMask *fieldmaskpb.FieldMask) []string {
	if fieldMask == nil || len(fieldMask.Paths) == 0 {
		return nil
	}
	return fieldMask.Paths
}

func (svc *SubscriptionService) applyFieldMaskToCheckpoint(checkpoint *pb.Checkpoint, paths []string) *pb.Checkpoint {
	if len(paths) == 0 {
		return checkpoint
	}

	filtered := &pb.Checkpoint{}
	for _, path := range paths {
		switch path {
		case "checkpoint.sequence_number":
			filtered.SequenceNumber = checkpoint.SequenceNumber
		case "checkpoint.digest":
			filtered.Digest = checkpoint.Digest
		case "checkpoint.summary":
			filtered.Summary = checkpoint.Summary
		case "checkpoint.signature":
			filtered.Signature = checkpoint.Signature
		case "checkpoint.contents":
			filtered.Contents = checkpoint.Contents
		case "checkpoint.transactions":
			filtered.Transactions = checkpoint.Transactions
		case "checkpoint.objects":
			filtered.Objects = checkpoint.Objects
		}
	}
	return filtered
}

func NewCheckpointBuffer(maxSize int) *CheckpointBuffer {
	return &CheckpointBuffer{
		checkpoints: list.New(),
		bySequence:  make(map[uint64]*list.Element),
		maxSize:     maxSize,
	}
}

func (b *CheckpointBuffer) Add(checkpoint *dto.CheckpointResponse) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if _, exists := b.bySequence[checkpoint.SequenceNumber]; exists {
		return
	}

	elem := b.checkpoints.PushBack(checkpoint)
	b.bySequence[checkpoint.SequenceNumber] = elem

	if b.oldest == 0 || checkpoint.SequenceNumber < b.oldest {
		b.oldest = checkpoint.SequenceNumber
	}
	if checkpoint.SequenceNumber > b.newest {
		b.newest = checkpoint.SequenceNumber
	}

	if b.checkpoints.Len() > b.maxSize {
		oldest := b.checkpoints.Front()
		if oldest != nil {
			b.checkpoints.Remove(oldest)
			if cp, ok := oldest.Value.(*dto.CheckpointResponse); ok {
				delete(b.bySequence, cp.SequenceNumber)
				if cp.SequenceNumber == b.oldest {
					b.updateOldest()
				}
			}
		}
	}
}

func (b *CheckpointBuffer) Get(sequence uint64) *dto.CheckpointResponse {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if elem, exists := b.bySequence[sequence]; exists {
		if cp, ok := elem.Value.(*dto.CheckpointResponse); ok {
			return cp
		}
	}
	return nil
}

func (b *CheckpointBuffer) GetRange(start, end uint64) []*dto.CheckpointResponse {
	b.mu.RLock()
	defer b.mu.RUnlock()

	var result []*dto.CheckpointResponse
	for seq := start; seq <= end; seq++ {
		if elem, exists := b.bySequence[seq]; exists {
			if cp, ok := elem.Value.(*dto.CheckpointResponse); ok {
				result = append(result, cp)
			}
		}
	}
	return result
}

func (b *CheckpointBuffer) Size() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.checkpoints.Len()
}

func (b *CheckpointBuffer) GetStats() (oldest, newest uint64, size int) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.oldest, b.newest, b.checkpoints.Len()
}

func (b *CheckpointBuffer) updateOldest() {
	b.oldest = 0
	for elem := b.checkpoints.Front(); elem != nil; elem = elem.Next() {
		if cp, ok := elem.Value.(*dto.CheckpointResponse); ok {
			if b.oldest == 0 || cp.SequenceNumber < b.oldest {
				b.oldest = cp.SequenceNumber
			}
		}
	}
}
