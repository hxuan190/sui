package nats

import (
	"context"
	"fmt"
	"time"

	"github.com/nats-io/nats.go"
)

type Client struct {
	conn *nats.Conn
	js   nats.JetStreamContext
	opts *ClientOptions
}

type ClientOptions struct {
	URL               string
	Name              string
	MaxReconnects     int
	ReconnectWait     time.Duration
	Timeout           time.Duration
	DrainTimeout      time.Duration
	PingInterval      time.Duration
	MaxPingsOut       int
	ReconnectHandler  func(*nats.Conn)
	DisconnectHandler func(*nats.Conn, error)
	ClosedHandler     func(*nats.Conn)
}

func DefaultClientOptions() *ClientOptions {
	return &ClientOptions{
		URL:           nats.DefaultURL,
		Name:          "sui-rpc-shard",
		MaxReconnects: -1,
		ReconnectWait: 2 * time.Second,
		Timeout:       10 * time.Second,
		DrainTimeout:  30 * time.Second,
		PingInterval:  2 * time.Minute,
		MaxPingsOut:   3,
	}
}

func NewClient(opts *ClientOptions) (*Client, error) {
	if opts == nil {
		opts = DefaultClientOptions()
	}

	natsOpts := []nats.Option{
		nats.Name(opts.Name),
		nats.MaxReconnects(opts.MaxReconnects),
		nats.ReconnectWait(opts.ReconnectWait),
		nats.Timeout(opts.Timeout),
		nats.DrainTimeout(opts.DrainTimeout),
		nats.PingInterval(opts.PingInterval),
		nats.MaxPingsOutstanding(opts.MaxPingsOut),
		nats.ReconnectBufSize(5 * 1024 * 1024),
	}

	if opts.ReconnectHandler != nil {
		natsOpts = append(natsOpts, nats.ReconnectHandler(opts.ReconnectHandler))
	}
	if opts.DisconnectHandler != nil {
		natsOpts = append(natsOpts, nats.DisconnectErrHandler(opts.DisconnectHandler))
	}
	if opts.ClosedHandler != nil {
		natsOpts = append(natsOpts, nats.ClosedHandler(opts.ClosedHandler))
	}

	conn, err := nats.Connect(opts.URL, natsOpts...)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to NATS: %w", err)
	}

	js, err := conn.JetStream()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to create JetStream context: %w", err)
	}

	return &Client{
		conn: conn,
		js:   js,
		opts: opts,
	}, nil
}

func (c *Client) Close() error {
	if c.conn != nil {
		return c.conn.Drain()
	}
	return nil
}

func (c *Client) IsConnected() bool {
	return c.conn != nil && c.conn.IsConnected()
}

func (c *Client) Stats() nats.Statistics {
	return c.conn.Stats()
}

func (c *Client) JetStream() nats.JetStreamContext {
	return c.js
}

func (c *Client) Conn() *nats.Conn {
	return c.conn
}

func (c *Client) Publish(subject string, data []byte) error {
	return c.conn.Publish(subject, data)
}

func (c *Client) PublishAsync(subject string, data []byte) (nats.PubAckFuture, error) {
	return c.js.PublishAsync(subject, data)
}

func (c *Client) Subscribe(subject string, handler nats.MsgHandler) (*nats.Subscription, error) {
	return c.conn.Subscribe(subject, handler)
}

func (c *Client) QueueSubscribe(subject, queue string, handler nats.MsgHandler) (*nats.Subscription, error) {
	return c.conn.QueueSubscribe(subject, queue, handler)
}

func (c *Client) Request(subject string, data []byte, timeout time.Duration) (*nats.Msg, error) {
	return c.conn.Request(subject, data, timeout)
}

func (c *Client) Flush() error {
	return c.conn.Flush()
}

func (c *Client) FlushTimeout(timeout time.Duration) error {
	return c.conn.FlushTimeout(timeout)
}

type HealthStatus struct {
	Connected     bool
	Reconnecting  bool
	LastError     error
	InMsgs        uint64
	OutMsgs       uint64
	InBytes       uint64
	OutBytes      uint64
	Reconnects    uint64
	ServerVersion string
}

func (c *Client) HealthCheck(ctx context.Context) (*HealthStatus, error) {
	status := &HealthStatus{
		Connected:    c.IsConnected(),
		Reconnecting: c.conn.IsReconnecting(),
	}

	if c.conn.LastError() != nil {
		status.LastError = c.conn.LastError()
	}

	stats := c.conn.Stats()
	status.InMsgs = stats.InMsgs
	status.OutMsgs = stats.OutMsgs
	status.InBytes = stats.InBytes
	status.OutBytes = stats.OutBytes
	status.Reconnects = stats.Reconnects

	if servers := c.conn.Servers(); len(servers) > 0 {
		status.ServerVersion = c.conn.ConnectedServerVersion()
	}

	if !status.Connected {
		return status, fmt.Errorf("not connected to NATS")
	}

	testSubject := fmt.Sprintf("_health.%s.%d", c.opts.Name, time.Now().UnixNano())
	testData := []byte("ping")

	msg, err := c.Request(testSubject, testData, 2*time.Second)
	if err != nil && err != nats.ErrNoResponders {
		return status, fmt.Errorf("health check failed: %w", err)
	}
	_ = msg

	return status, nil
}
