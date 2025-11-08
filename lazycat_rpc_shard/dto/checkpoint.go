package dto

// CheckpointResponse represents a Sui checkpoint
type CheckpointResponse struct {
	CheckpointID             string   `json:"checkpoint_id"`
	SequenceNumber           uint64   `json:"sequence_number"`
	Digest                   string   `json:"digest"`
	PreviousDigest           string   `json:"previous_digest,omitempty"`
	EpochID                  uint64   `json:"epoch_id"`
	NetworkTotalTransactions uint64   `json:"network_total_transactions"`
	Timestamp                uint64   `json:"timestamp"`
	Transactions             []string `json:"transactions,omitempty"`
}
