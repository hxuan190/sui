package nats

import (
	"fmt"
	"time"

	"github.com/nats-io/nats.go"
)

type StreamConfig struct {
	Name          string
	Subjects      []string
	Retention     nats.RetentionPolicy
	Storage       nats.StorageType
	Replicas      int
	MaxAge        time.Duration
	MaxBytes      int64
	MaxMsgSize    int32
	Discard       nats.DiscardPolicy
	MaxConsumers  int
	MaxMsgs       int64
	MaxMsgsPerSub int64
	Duplicates    time.Duration
}

func DefaultStreamConfig(name string) *StreamConfig {
	return &StreamConfig{
		Name:          name,
		Subjects:      []string{fmt.Sprintf("%s.*", name)},
		Retention:     nats.WorkQueuePolicy,
		Storage:       nats.FileStorage,
		Replicas:      3,
		MaxAge:        24 * time.Hour,
		MaxBytes:      50 * 1024 * 1024 * 1024,
		MaxMsgSize:    10 * 1024 * 1024,
		Discard:       nats.DiscardOld,
		MaxConsumers:  -1,
		MaxMsgs:       -1,
		MaxMsgsPerSub: -1,
		Duplicates:    2 * time.Minute,
	}
}

func (c *Client) CreateStream(cfg *StreamConfig) (*nats.StreamInfo, error) {
	streamCfg := &nats.StreamConfig{
		Name:         cfg.Name,
		Subjects:     cfg.Subjects,
		Retention:    cfg.Retention,
		Storage:      cfg.Storage,
		Replicas:     cfg.Replicas,
		MaxAge:       cfg.MaxAge,
		MaxBytes:     cfg.MaxBytes,
		MaxMsgSize:   cfg.MaxMsgSize,
		Discard:      cfg.Discard,
		MaxConsumers: cfg.MaxConsumers,
		MaxMsgs:      cfg.MaxMsgs,
		Duplicates:   cfg.Duplicates,
	}

	return c.js.AddStream(streamCfg)
}

func (c *Client) UpdateStream(cfg *StreamConfig) (*nats.StreamInfo, error) {
	streamCfg := &nats.StreamConfig{
		Name:         cfg.Name,
		Subjects:     cfg.Subjects,
		Retention:    cfg.Retention,
		Storage:      cfg.Storage,
		Replicas:     cfg.Replicas,
		MaxAge:       cfg.MaxAge,
		MaxBytes:     cfg.MaxBytes,
		MaxMsgSize:   cfg.MaxMsgSize,
		Discard:      cfg.Discard,
		MaxConsumers: cfg.MaxConsumers,
		MaxMsgs:      cfg.MaxMsgs,
		Duplicates:   cfg.Duplicates,
	}

	return c.js.UpdateStream(streamCfg)
}

func (c *Client) DeleteStream(name string) error {
	return c.js.DeleteStream(name)
}

func (c *Client) StreamInfo(name string) (*nats.StreamInfo, error) {
	return c.js.StreamInfo(name)
}

func (c *Client) StreamExists(name string) bool {
	_, err := c.js.StreamInfo(name)
	return err == nil
}

func (c *Client) ListStreams() <-chan *nats.StreamInfo {
	return c.js.Streams()
}

func (c *Client) PurgeStream(name string) error {
	return c.js.PurgeStream(name)
}

func (c *Client) CreateSuiObjectsStream() (*nats.StreamInfo, error) {
	subjects := make([]string, 256)
	for i := 0; i < 256; i++ {
		subjects[i] = fmt.Sprintf("sui.objects.%02x", i)
	}

	cfg := &StreamConfig{
		Name:       "SUI_OBJECTS",
		Subjects:   subjects,
		Retention:  nats.WorkQueuePolicy,
		Storage:    nats.FileStorage,
		Replicas:   3,
		MaxAge:     24 * time.Hour,
		MaxBytes:   50 * 1024 * 1024 * 1024,
		MaxMsgSize: 10 * 1024 * 1024,
		Discard:    nats.DiscardOld,
		Duplicates: 2 * time.Minute,
	}

	return c.CreateStream(cfg)
}

type StreamStats struct {
	Name      string
	Subjects  []string
	Messages  uint64
	Bytes     uint64
	FirstSeq  uint64
	LastSeq   uint64
	Consumers int
	State     nats.StreamState
}

func (c *Client) GetStreamStats(name string) (*StreamStats, error) {
	info, err := c.js.StreamInfo(name)
	if err != nil {
		return nil, fmt.Errorf("failed to get stream info: %w", err)
	}

	return &StreamStats{
		Name:      info.Config.Name,
		Subjects:  info.Config.Subjects,
		Messages:  info.State.Msgs,
		Bytes:     info.State.Bytes,
		FirstSeq:  info.State.FirstSeq,
		LastSeq:   info.State.LastSeq,
		Consumers: info.State.Consumers,
		State:     info.State,
	}, nil
}
