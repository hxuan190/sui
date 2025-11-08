package nats

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
)

func TestDefaultClientOptions(t *testing.T) {
	opts := DefaultClientOptions()

	if opts.URL != nats.DefaultURL {
		t.Errorf("expected URL %s, got %s", nats.DefaultURL, opts.URL)
	}
	if opts.Name != "sui-rpc-shard" {
		t.Errorf("expected Name 'sui-rpc-shard', got %s", opts.Name)
	}
	if opts.MaxReconnects != -1 {
		t.Errorf("expected MaxReconnects -1, got %d", opts.MaxReconnects)
	}
	if opts.ReconnectWait != 2*time.Second {
		t.Errorf("expected ReconnectWait 2s, got %v", opts.ReconnectWait)
	}
}

func TestClientCreation(t *testing.T) {
	t.Skip("Requires NATS server running")

	opts := DefaultClientOptions()
	opts.URL = "nats://localhost:4222"

	client, err := NewClient(opts)
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	defer client.Close()

	if !client.IsConnected() {
		t.Error("client should be connected")
	}
}

func TestClientHealthCheck(t *testing.T) {
	t.Skip("Requires NATS server running")

	opts := DefaultClientOptions()
	opts.URL = "nats://localhost:4222"

	client, err := NewClient(opts)
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	defer client.Close()

	ctx := context.Background()
	status, err := client.HealthCheck(ctx)
	if err != nil {
		t.Fatalf("health check failed: %v", err)
	}

	if !status.Connected {
		t.Error("client should be connected")
	}
}

func TestClientStats(t *testing.T) {
	t.Skip("Requires NATS server running")

	opts := DefaultClientOptions()
	opts.URL = "nats://localhost:4222"

	client, err := NewClient(opts)
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	defer client.Close()

	stats := client.Stats()
	fmt.Printf("Stats: %+v\n", stats)
}

func TestPublishSubscribe(t *testing.T) {
	t.Skip("Requires NATS server running")

	opts := DefaultClientOptions()
	opts.URL = "nats://localhost:4222"

	client, err := NewClient(opts)
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	defer client.Close()

	subject := "test.subject"
	received := make(chan []byte, 1)

	_, err = client.Subscribe(subject, func(msg *nats.Msg) {
		received <- msg.Data
	})
	if err != nil {
		t.Fatalf("failed to subscribe: %v", err)
	}

	testData := []byte("test message")
	err = client.Publish(subject, testData)
	if err != nil {
		t.Fatalf("failed to publish: %v", err)
	}

	select {
	case data := <-received:
		if string(data) != string(testData) {
			t.Errorf("expected %s, got %s", testData, data)
		}
	case <-time.After(2 * time.Second):
		t.Error("timeout waiting for message")
	}
}

func TestRequest(t *testing.T) {
	t.Skip("Requires NATS server running")

	opts := DefaultClientOptions()
	opts.URL = "nats://localhost:4222"

	client, err := NewClient(opts)
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	defer client.Close()

	subject := "test.request"

	_, err = client.Subscribe(subject, func(msg *nats.Msg) {
		msg.Respond([]byte("response"))
	})
	if err != nil {
		t.Fatalf("failed to subscribe: %v", err)
	}

	msg, err := client.Request(subject, []byte("request"), 2*time.Second)
	if err != nil {
		t.Fatalf("failed to request: %v", err)
	}

	if string(msg.Data) != "response" {
		t.Errorf("expected 'response', got %s", msg.Data)
	}
}

func TestFlush(t *testing.T) {
	t.Skip("Requires NATS server running")

	opts := DefaultClientOptions()
	opts.URL = "nats://localhost:4222"

	client, err := NewClient(opts)
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	defer client.Close()

	err = client.Flush()
	if err != nil {
		t.Errorf("flush failed: %v", err)
	}

	err = client.FlushTimeout(2 * time.Second)
	if err != nil {
		t.Errorf("flush with timeout failed: %v", err)
	}
}

func TestReconnectHandlers(t *testing.T) {
	opts := DefaultClientOptions()
	opts.URL = "nats://localhost:4222"
	opts.ReconnectHandler = func(nc *nats.Conn) {
		// Handler set
	}
	opts.DisconnectHandler = func(nc *nats.Conn, err error) {
		// Handler set
	}
	opts.ClosedHandler = func(nc *nats.Conn) {
		// Handler set
	}

	if opts.ReconnectHandler == nil {
		t.Error("ReconnectHandler should be set")
	}
	if opts.DisconnectHandler == nil {
		t.Error("DisconnectHandler should be set")
	}
	if opts.ClosedHandler == nil {
		t.Error("ClosedHandler should be set")
	}
}

func TestDefaultStreamConfig(t *testing.T) {
	cfg := DefaultStreamConfig("TEST_STREAM")

	if cfg.Name != "TEST_STREAM" {
		t.Errorf("expected Name 'TEST_STREAM', got %s", cfg.Name)
	}
	if len(cfg.Subjects) != 1 || cfg.Subjects[0] != "TEST_STREAM.*" {
		t.Errorf("expected subjects ['TEST_STREAM.*'], got %v", cfg.Subjects)
	}
	if cfg.Retention != nats.WorkQueuePolicy {
		t.Errorf("expected WorkQueuePolicy, got %v", cfg.Retention)
	}
	if cfg.Storage != nats.FileStorage {
		t.Errorf("expected FileStorage, got %v", cfg.Storage)
	}
	if cfg.Replicas != 3 {
		t.Errorf("expected Replicas 3, got %d", cfg.Replicas)
	}
}

func TestDefaultConsumerConfig(t *testing.T) {
	cfg := DefaultConsumerConfig("TEST_STREAM", "test-consumer")

	if cfg.Stream != "TEST_STREAM" {
		t.Errorf("expected Stream 'TEST_STREAM', got %s", cfg.Stream)
	}
	if cfg.Name != "test-consumer" {
		t.Errorf("expected Name 'test-consumer', got %s", cfg.Name)
	}
	if cfg.Durable != "test-consumer" {
		t.Errorf("expected Durable 'test-consumer', got %s", cfg.Durable)
	}
	if cfg.DeliverPolicy != nats.DeliverAllPolicy {
		t.Errorf("expected DeliverAllPolicy, got %v", cfg.DeliverPolicy)
	}
	if cfg.AckPolicy != nats.AckExplicitPolicy {
		t.Errorf("expected AckExplicitPolicy, got %v", cfg.AckPolicy)
	}
}
