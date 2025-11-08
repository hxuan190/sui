package nats

import (
	"fmt"
	"time"

	"github.com/nats-io/nats.go"
)

type ConsumerConfig struct {
	Stream         string
	Name           string
	Durable        string
	FilterSubjects []string
	DeliverPolicy  nats.DeliverPolicy
	AckPolicy      nats.AckPolicy
	AckWait        time.Duration
	MaxDeliver     int
	MaxAckPending  int
	ReplayPolicy   nats.ReplayPolicy
	RateLimit      uint64
	Heartbeat      time.Duration
	MaxWaiting     int
}

func DefaultConsumerConfig(stream, name string) *ConsumerConfig {
	return &ConsumerConfig{
		Stream:        stream,
		Name:          name,
		Durable:       name,
		DeliverPolicy: nats.DeliverAllPolicy,
		AckPolicy:     nats.AckExplicitPolicy,
		AckWait:       30 * time.Second,
		MaxDeliver:    3,
		MaxAckPending: 1000,
		ReplayPolicy:  nats.ReplayInstantPolicy,
		Heartbeat:     5 * time.Second, // Only valid for push-based consumers
		MaxWaiting:    0,
	}
}

func (c *Client) CreateConsumer(cfg *ConsumerConfig) (*nats.ConsumerInfo, error) {
	consumerCfg := &nats.ConsumerConfig{
		Name:           cfg.Name,
		Durable:        cfg.Durable,
		FilterSubjects: cfg.FilterSubjects,
		DeliverPolicy:  cfg.DeliverPolicy,
		AckPolicy:      cfg.AckPolicy,
		AckWait:        cfg.AckWait,
		MaxDeliver:     cfg.MaxDeliver,
		MaxAckPending:  cfg.MaxAckPending,
		ReplayPolicy:   cfg.ReplayPolicy,
		RateLimit:      cfg.RateLimit,
		MaxWaiting:     cfg.MaxWaiting,
		Heartbeat:      cfg.Heartbeat,
	}

	return c.js.AddConsumer(cfg.Stream, consumerCfg)
}

func (c *Client) DeleteConsumer(stream, name string) error {
	return c.js.DeleteConsumer(stream, name)
}

func (c *Client) ConsumerInfo(stream, name string) (*nats.ConsumerInfo, error) {
	return c.js.ConsumerInfo(stream, name)
}

func (c *Client) SubscribeToStream(stream, consumer string, handler nats.MsgHandler, opts ...nats.SubOpt) (*nats.Subscription, error) {
	return c.js.Subscribe("", handler, append(opts, nats.Bind(stream, consumer))...)
}

func (c *Client) SubscribeSyncToStream(stream, consumer string, opts ...nats.SubOpt) (*nats.Subscription, error) {
	return c.js.SubscribeSync("", append(opts, nats.Bind(stream, consumer))...)
}

func (c *Client) PullSubscribe(stream, consumer string, opts ...nats.SubOpt) (*nats.Subscription, error) {
	return c.js.PullSubscribe("", consumer, append(opts, nats.BindStream(stream))...)
}

func (c *Client) QueueSubscribeToStream(stream, consumer, queue string, handler nats.MsgHandler, opts ...nats.SubOpt) (*nats.Subscription, error) {
	return c.js.QueueSubscribe("", queue, handler, append(opts, nats.Bind(stream, consumer))...)
}

func (c *Client) CreateShardConsumer(nodeID uint8, prefixStart, prefixEnd uint8) (*nats.ConsumerInfo, error) {
	subjects := make([]string, 0, prefixEnd-prefixStart+1)
	for prefix := prefixStart; prefix <= prefixEnd; prefix++ {
		subjects = append(subjects, fmt.Sprintf("sui.objects.%02x", prefix))
		if prefix == prefixEnd {
			break
		}
	}

	cfg := &ConsumerConfig{
		Stream:         "SUI_OBJECTS",
		Name:           fmt.Sprintf("node-%d", nodeID),
		Durable:        fmt.Sprintf("node-%d-durable", nodeID),
		FilterSubjects: subjects,
		DeliverPolicy:  nats.DeliverAllPolicy,
		AckPolicy:      nats.AckExplicitPolicy,
		AckWait:        30 * time.Second,
		MaxDeliver:     3,
		MaxAckPending:  1000,
		ReplayPolicy:   nats.ReplayInstantPolicy,
		MaxWaiting:     0,
		Heartbeat:      5 * time.Second,
	}

	return c.CreateConsumer(cfg)
}

type ConsumerStats struct {
	Stream         string
	Name           string
	NumPending     uint64
	NumAckPending  int
	NumRedelivered uint64
	NumWaiting     int
	LastDelivered  time.Time
}

func (c *Client) GetConsumerStats(stream, name string) (*ConsumerStats, error) {
	info, err := c.js.ConsumerInfo(stream, name)
	if err != nil {
		return nil, fmt.Errorf("failed to get consumer info: %w", err)
	}

	var lastDelivered time.Time
	if info.Delivered.Last != nil {
		lastDelivered = *info.Delivered.Last
	}

	return &ConsumerStats{
		Stream:         stream,
		Name:           info.Name,
		NumPending:     info.NumPending,
		NumAckPending:  info.NumAckPending,
		NumRedelivered: uint64(info.NumRedelivered),
		NumWaiting:     info.NumWaiting,
		LastDelivered:  lastDelivered,
	}, nil
}
