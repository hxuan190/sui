package node_services

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	json "github.com/bytedance/sonic"
	"github.com/hxuan190/guppy_rpc/dto"
	"github.com/hxuan190/guppy_rpc/nats"
	pb "github.com/hxuan190/guppy_rpc/proto/sui/rpc/v2"
	natsclient "github.com/nats-io/nats.go"
	"github.com/rs/zerolog/log"
)

type IngestService struct {
	natsClient   *nats.Client
	pebbleSvc    *PebbleService
	typeIndexSvc *TypeIndexService
	indexBatcher *IndexBatcher     // Batched index writes
	txStore      *TransactionStore // Optional transaction cache
	nodeID       uint8
	prefixStart  uint8
	prefixEnd    uint8
	subscription *natsclient.Subscription

	messagesReceived      atomic.Uint64
	messagesProcessed     atomic.Uint64
	messagesFailed        atomic.Uint64
	objectsStored         atomic.Uint64
	transactionsStored    atomic.Uint64
	lastCleanupCheckpoint atomic.Uint64
	totalProcessingTimeMs atomic.Uint64
	indexOperations       atomic.Uint64
	indexFailures         atomic.Uint64
	batchesProcessed      atomic.Uint64

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	closed atomic.Bool
}

type IngestConfig struct {
	NodeID                  uint8
	PrefixStart             uint8
	PrefixEnd               uint8
	TransactionCacheEnabled bool
	TransactionStore        *TransactionStore
	BatchSize               int           // Index batch size (default: 1000)
	BatchFlushInterval      time.Duration // Batch flush interval (default: 5s)
}

func NewIngestService(natsClient *nats.Client, pebbleSvc *PebbleService, typeIndexSvc *TypeIndexService, txStore *TransactionStore, cfg *IngestConfig) *IngestService {
	ctx, cancel := context.WithCancel(context.Background())

	batchSize := cfg.BatchSize
	if batchSize <= 0 {
		batchSize = 1000
	}
	batchFlushInterval := cfg.BatchFlushInterval
	if batchFlushInterval <= 0 {
		batchFlushInterval = 5 * time.Second
	}

	svc := &IngestService{
		natsClient:   natsClient,
		pebbleSvc:    pebbleSvc,
		typeIndexSvc: typeIndexSvc,
		indexBatcher: NewIndexBatcher(typeIndexSvc, batchSize, batchFlushInterval),
		txStore:      txStore,
		nodeID:       cfg.NodeID,
		prefixStart:  cfg.PrefixStart,
		prefixEnd:    cfg.PrefixEnd,
		ctx:          ctx,
		cancel:       cancel,
	}

	if txStore != nil {
		log.Info().Msg("Transaction cache enabled for IngestService")
	}

	log.Info().
		Int("batch_size", batchSize).
		Dur("flush_interval", batchFlushInterval).
		Msg("IndexBatcher configured for IngestService")

	return svc
}

func (s *IngestService) Start() error {
	if s.closed.Load() {
		return fmt.Errorf("ingest service already closed")
	}

	log.Info().
		Uint8("node_id", s.nodeID).
		Uint8("prefix_start", s.prefixStart).
		Uint8("prefix_end", s.prefixEnd).
		Msg("Starting ingest service")

	consumerInfo, err := s.natsClient.CreateShardConsumer(s.nodeID, s.prefixStart, s.prefixEnd)
	if err != nil {
		return fmt.Errorf("failed to create shard consumer: %w", err)
	}

	log.Info().
		Str("consumer", consumerInfo.Name).
		Str("stream", consumerInfo.Stream).
		Int("filter_subjects", len(consumerInfo.Config.FilterSubjects)).
		Msg("Created NATS consumer")

	sub, err := s.natsClient.SubscribeToStream(
		"SUI_OBJECTS",
		fmt.Sprintf("node-%d", s.nodeID),
		s.handleMessage,
	)
	if err != nil {
		return fmt.Errorf("failed to subscribe to stream: %w", err)
	}

	s.subscription = sub

	// Start IndexBatcher
	if err := s.indexBatcher.Start(s.ctx); err != nil {
		return fmt.Errorf("failed to start index batcher: %w", err)
	}

	s.wg.Add(1)
	go s.metricsWorker()

	// Start cleanup worker if transaction cache is enabled
	if s.txStore != nil {
		s.wg.Add(1)
		go s.cleanupWorker()
	}

	log.Info().Msg("Ingest service started successfully")
	return nil
}

func (s *IngestService) Shutdown() error {
	if s.closed.Swap(true) {
		return nil
	}

	log.Info().Msg("Shutting down ingest service")

	if s.subscription != nil {
		if err := s.subscription.Unsubscribe(); err != nil {
			log.Error().Err(err).Msg("Failed to unsubscribe")
		}
	}

	// Stop IndexBatcher (flushes remaining items)
	if s.indexBatcher != nil {
		if err := s.indexBatcher.Stop(); err != nil {
			log.Error().Err(err).Msg("Failed to stop index batcher")
		}
	}

	s.cancel()
	s.wg.Wait()

	log.Info().
		Uint64("messages_received", s.messagesReceived.Load()).
		Uint64("messages_processed", s.messagesProcessed.Load()).
		Uint64("messages_failed", s.messagesFailed.Load()).
		Uint64("objects_stored", s.objectsStored.Load()).
		Msg("Ingest service shutdown complete")

	return nil
}

func (s *IngestService) handleMessage(msg *natsclient.Msg) {
	s.messagesReceived.Add(1)
	startTime := time.Now()

	if err := s.processMessage(msg); err != nil {
		s.messagesFailed.Add(1)
		log.Error().
			Err(err).
			Str("subject", msg.Subject).
			Msg("Failed to process message")

		if err := msg.Nak(); err != nil {
			log.Error().Err(err).Msg("Failed to NAK message")
		}
		return
	}

	processingTime := time.Since(startTime)
	s.totalProcessingTimeMs.Add(uint64(processingTime.Milliseconds()))
	s.messagesProcessed.Add(1)

	if err := msg.Ack(); err != nil {
		log.Error().Err(err).Msg("Failed to ACK message")
	}
}

func (s *IngestService) processMessage(msg *natsclient.Msg) error {
	suiObj, err := dto.DecodeBCSObjectToSuiObject(msg.Data)
	if err != nil {
		return fmt.Errorf("failed to decode BCS object: %w", err)
	}

	if suiObj.Data == nil {
		return fmt.Errorf("object data is nil")
	}

	objectID := suiObj.Data.ObjectID
	objectType := suiObj.Data.Type

	objJSON, err := json.Marshal(suiObj)
	if err != nil {
		return fmt.Errorf("failed to marshal object: %w", err)
	}

	if err := s.pebbleSvc.Set([]byte(objectID), objJSON); err != nil {
		return fmt.Errorf("failed to store object: %w", err)
	}

	if objectType != "" {
		s.indexOperations.Add(1)
		if err := s.indexBatcher.Add(objectType, []byte(objectID)); err != nil {
			s.indexFailures.Add(1)
			log.Warn().
				Err(err).
				Str("object_id", objectID).
				Str("object_type", objectType).
				Msg("Failed to batch index object by type")
		}
	}

	if suiObj.Data.Owner.Type == dto.OwnerTypeAddress {
		owner := suiObj.Data.Owner.GetAddress()
		if owner != "" {
			if err := s.typeIndexSvc.IndexByOwner(owner, []byte(objectID)); err != nil {
				log.Warn().
					Err(err).
					Str("object_id", objectID).
					Str("owner", owner).
					Msg("Failed to index object by owner")
			}
		}
	} else if suiObj.Data.Owner.Type == dto.OwnerTypeObject {
		owner := suiObj.Data.Owner.GetObjectID()
		if owner != "" {
			if err := s.typeIndexSvc.IndexByOwner(owner, []byte(objectID)); err != nil {
				log.Warn().
					Err(err).
					Str("object_id", objectID).
					Str("owner", owner).
					Msg("Failed to index object by owner")
			}
		}
	}

	s.objectsStored.Add(1)

	return nil
}

func (s *IngestService) metricsWorker() {
	defer s.wg.Done()

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			received := s.messagesReceived.Load()
			processed := s.messagesProcessed.Load()
			failed := s.messagesFailed.Load()
			stored := s.objectsStored.Load()
			indexOps := s.indexOperations.Load()
			indexFails := s.indexFailures.Load()
			totalTime := s.totalProcessingTimeMs.Load()

			var avgProcessingTime float64
			if processed > 0 {
				avgProcessingTime = float64(totalTime) / float64(processed)
			}

			var throughput float64
			if processed > 0 {
				throughput = float64(processed) / 30.0
			}

			logEvent := log.Info().
				Uint64("messages_received", received).
				Uint64("messages_processed", processed).
				Uint64("messages_failed", failed).
				Uint64("objects_stored", stored).
				Uint64("index_operations", indexOps).
				Uint64("index_failures", indexFails).
				Float64("avg_processing_ms", avgProcessingTime).
				Float64("throughput_per_sec", throughput).
				Float64("success_rate", float64(processed)/float64(received)*100)

			if s.txStore != nil {
				txStored := s.transactionsStored.Load()
				logEvent = logEvent.Uint64("transactions_stored", txStored)
			}

			logEvent.Msg("Ingest service metrics")
		}
	}
}

func (s *IngestService) GetMetrics() map[string]uint64 {
	received := s.messagesReceived.Load()
	processed := s.messagesProcessed.Load()
	totalTime := s.totalProcessingTimeMs.Load()

	var avgProcessingTime uint64
	if processed > 0 {
		avgProcessingTime = totalTime / processed
	}

	metrics := map[string]uint64{
		"messages_received":    s.messagesReceived.Load(),
		"messages_processed":   s.messagesProcessed.Load(),
		"messages_failed":      s.messagesFailed.Load(),
		"objects_stored":       s.objectsStored.Load(),
		"index_operations":     s.indexOperations.Load(),
		"index_failures":       s.indexFailures.Load(),
		"batches_processed":    s.batchesProcessed.Load(),
		"total_processing_ms":  totalTime,
		"avg_processing_ms":    avgProcessingTime,
		"success_rate_percent": 0,
	}

	if received > 0 {
		metrics["success_rate_percent"] = (processed * 100) / received
	}

	// Add batcher metrics
	if s.indexBatcher != nil {
		batcherStats := s.indexBatcher.GetStats()
		metrics["batcher_items_buffered"] = batcherStats.ItemsBuffered
		metrics["batcher_batches_flushed"] = batcherStats.BatchesFlushed
		metrics["batcher_items_flushed"] = batcherStats.ItemsFlushed
		metrics["batcher_flush_errors"] = batcherStats.FlushErrors
		metrics["batcher_current_buffer"] = batcherStats.CurrentBuffer
	}

	if s.txStore != nil {
		metrics["transactions_stored"] = s.transactionsStored.Load()
		metrics["last_cleanup_checkpoint"] = s.lastCleanupCheckpoint.Load()
	}

	return metrics
}

// StoreCheckpointTransactions stores transactions from a checkpoint
// Only stores transactions that hash to this shard's ID for efficient distribution
func (s *IngestService) StoreCheckpointTransactions(checkpoint uint64, transactions []*pb.Transaction) error {
	if s.txStore == nil {
		return nil // Transaction cache not enabled
	}

	stored := 0
	skipped := 0

	for _, tx := range transactions {
		if tx == nil || tx.Digest == nil {
			continue
		}

		digest := *tx.Digest
		if digest == "" {
			log.Warn().Msg("Transaction has empty digest, skipping")
			continue
		}

		// Only store transactions that belong to this shard (consistent hashing)
		if !s.shouldStoreTransaction(digest) {
			skipped++
			continue
		}

		// Store in transaction cache
		if err := s.txStore.Store(checkpoint, digest, tx); err != nil {
			log.Warn().
				Err(err).
				Uint64("checkpoint", checkpoint).
				Str("digest", digest).
				Msg("Failed to store transaction")
			continue
		}

		stored++
	}

	s.transactionsStored.Add(uint64(stored))

	log.Debug().
		Uint64("checkpoint", checkpoint).
		Int("stored", stored).
		Int("skipped", skipped).
		Int("total", len(transactions)).
		Msg("Stored checkpoint transactions")

	return nil
}

// shouldStoreTransaction determines if this shard should store the transaction
// Uses FNV-1a hash for consistent distribution (same as LedgerService)
func (s *IngestService) shouldStoreTransaction(digest string) bool {
	// Use FNV-1a hash for fast, uniform distribution
	h := uint32(2166136261)
	for i := 0; i < len(digest); i++ {
		h ^= uint32(digest[i])
		h *= 16777619
	}

	// Determine target shard (assuming 4 shards for now, should match config)
	// TODO: Get shard count from config
	totalShards := uint32(4) // Should match SHARD_CONFIG
	targetShard := uint8(h % totalShards)

	return targetShard == s.nodeID
}

// cleanupWorker periodically cleans up old checkpoints from transaction cache
func (s *IngestService) cleanupWorker() {
	defer s.wg.Done()

	// Run cleanup every 10 minutes
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			if s.txStore == nil {
				return
			}

			// Get current checkpoint from stats
			stats := s.txStore.GetStats()
			if stats.NewestCheckpoint == 0 {
				continue
			}

			// Trigger cleanup
			if err := s.txStore.CleanupOldCheckpoints(stats.NewestCheckpoint); err != nil {
				log.Error().
					Err(err).
					Uint64("checkpoint", stats.NewestCheckpoint).
					Msg("Failed to cleanup old checkpoints")
			} else {
				s.lastCleanupCheckpoint.Store(stats.NewestCheckpoint)
				log.Info().
					Uint64("checkpoint", stats.NewestCheckpoint).
					Uint64("oldest", stats.OldestCheckpoint).
					Uint64("count", stats.TransactionCount).
					Msg("Transaction cache cleanup completed")
			}
		}
	}
}
