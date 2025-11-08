package services

import (
	"context"
	"sync"
	"time"

	commonCtx "github.com/alphabatem/common/context"
	"github.com/hxuan190/guppy_rpc/dto"
	"github.com/rs/zerolog/log"
)

type CheckpointService struct {
	commonCtx.DefaultService
	latestCheckpoint *dto.CheckpointResponse
	mu               sync.RWMutex
}

const CHECKPOINT_SVC = "checkpoint_svc"

func (svc *CheckpointService) Id() string {
	return CHECKPOINT_SVC
}

func (svc *CheckpointService) Configure(ctx *commonCtx.Context) error {
	svc.latestCheckpoint = &dto.CheckpointResponse{
		CheckpointID:             "genesis",
		SequenceNumber:           0,
		Digest:                   "",
		EpochID:                  0,
		NetworkTotalTransactions: 0,
		Timestamp:                uint64(time.Now().UnixMilli()),
	}
	return svc.DefaultService.Configure(ctx)
}

func (svc *CheckpointService) Start() error {
	log.Info().Msg("CheckpointService started")
	return nil
}

func (svc *CheckpointService) Shutdown() {
	log.Info().Msg("CheckpointService shutting down")
}

func (svc *CheckpointService) GetLatestCheckpoint(ctx context.Context) (*dto.CheckpointResponse, error) {
	svc.mu.RLock()
	defer svc.mu.RUnlock()

	checkpoint := &dto.CheckpointResponse{
		CheckpointID:             svc.latestCheckpoint.CheckpointID,
		SequenceNumber:           svc.latestCheckpoint.SequenceNumber,
		Digest:                   svc.latestCheckpoint.Digest,
		PreviousDigest:           svc.latestCheckpoint.PreviousDigest,
		EpochID:                  svc.latestCheckpoint.EpochID,
		NetworkTotalTransactions: svc.latestCheckpoint.NetworkTotalTransactions,
		Timestamp:                svc.latestCheckpoint.Timestamp,
		Transactions:             svc.latestCheckpoint.Transactions,
	}

	return checkpoint, nil
}

func (svc *CheckpointService) UpdateCheckpoint(checkpoint *dto.CheckpointResponse) {
	svc.mu.Lock()
	defer svc.mu.Unlock()

	if checkpoint.SequenceNumber > svc.latestCheckpoint.SequenceNumber {
		svc.latestCheckpoint = checkpoint
		log.Debug().
			Uint64("sequence", checkpoint.SequenceNumber).
			Str("digest", checkpoint.Digest).
			Msg("Checkpoint updated")
	}
}

func (svc *CheckpointService) GetCheckpointSequence() uint64 {
	svc.mu.RLock()
	defer svc.mu.RUnlock()
	return svc.latestCheckpoint.SequenceNumber
}
