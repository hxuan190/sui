# NATS Client Library

Go client library for NATS JetStream integration in the Sui RPC Shard system.

## Features

- ✅ Connection management with automatic reconneaction
- ✅ JetStream stream management
- ✅ Consumer management with durable subscriptions
- ✅ Health checking and monitoring
- ✅ Publish/Subscribe patterns
- ✅ Request/Reply patterns
- ✅ Pull and push consumers
- ✅ Comprehensive error handling
- ✅ Thread-safe operations

## Installation

```bash
go get github.com/nats-io/nats.go
```

## Quick Start

### Create a Client

```go
import "github.com/your-org/guppy_rpc/nats"

opts := nats.DefaultClientOptions()
opts.URL = "nats://localhost:4222,localhost:4223,localhost:4224"
opts.Name = "sui-rpc-shard"

client, err := nats.NewClient(opts)
if err != nil {
    log.Fatal(err)
}
defer client.Close()
```

### Create SUI_OBJECTS Stream

```go
// Create stream with all 256 hex prefix subjects
info, err := client.CreateSuiObjectsStream()
if err != nil {
    log.Fatal(err)
}

fmt.Printf("Stream created: %s\n", info.Config.Name)
```

### Create Shard Consumer

```go
// Node 1: prefixes 00-33
consumerInfo, err := client.CreateShardConsumer(
    1,    // nodeID
    0x00, // prefixStart
    0x33, // prefixEnd
)
if err != nil {
    log.Fatal(err)
}

fmt.Printf("Consumer created: %s\n", consumerInfo.Name)
```

### Subscribe to Messages

```go
// Push consumer (automatic delivery)
sub, err := client.Subscribe("SUI_OBJECTS", "node-1", func(msg *nats.Msg) {
    // Process message
    var obj dto.SuiObject
    err := bcs.Unmarshal(msg.Data, &obj)
    if err != nil {
        log.Printf("Failed to decode: %v", err)
        msg.Nak() // Negative acknowledgment
        return
    }
    
    // Store object
    storeService.StoreObject(&obj)
    
    // Acknowledge message
    msg.Ack()
})
if err != nil {
    log.Fatal(err)
}
defer sub.Unsubscribe()
```

### Pull Consumer

```go
// Pull consumer (manual fetch)
sub, err := client.PullSubscribe("SUI_OBJECTS", "node-1")
if err != nil {
    log.Fatal(err)
}
defer sub.Unsubscribe()

// Fetch messages in batches
for {
    msgs, err := sub.Fetch(100, nats.MaxWait(5*time.Second))
    if err != nil {
        log.Printf("Fetch error: %v", err)
        continue
    }
    
    for _, msg := range msgs {
        // Process message
        processMessage(msg)
        msg.Ack()
    }
}
```

### Publish Messages

```go
// Publish to specific subject
subject := "sui.objects.8f"
data := []byte("object data")

err := client.Publish(subject, data)
if err != nil {
    log.Fatal(err)
}

// Async publish for better performance
future, err := client.PublishAsync(subject, data)
if err != nil {
    log.Fatal(err)
}

// Wait for acknowledgment
select {
case <-future.Ok():
    fmt.Println("Published successfully")
case err := <-future.Err():
    fmt.Printf("Publish failed: %v\n", err)
}
```

### Health Check

```go
ctx := context.Background()
status, err := client.HealthCheck(ctx)
if err != nil {
    log.Printf("Health check failed: %v", err)
}

fmt.Printf("Connected: %v\n", status.Connected)
fmt.Printf("In Messages: %d\n", status.InMsgs)
fmt.Printf("Out Messages: %d\n", status.OutMsgs)
fmt.Printf("Reconnects: %d\n", status.Reconnects)
```

### Stream Statistics

```go
stats, err := client.GetStreamStats("SUI_OBJECTS")
if err != nil {
    log.Fatal(err)
}

fmt.Printf("Messages: %d\n", stats.Messages)
fmt.Printf("Bytes: %d\n", stats.Bytes)
fmt.Printf("Consumers: %d\n", stats.Consumers)
```

### Consumer Statistics

```go
stats, err := client.GetConsumerStats("SUI_OBJECTS", "node-1")
if err != nil {
    log.Fatal(err)
}

fmt.Printf("Pending: %d\n", stats.NumPending)
fmt.Printf("Ack Pending: %d\n", stats.NumAckPending)
fmt.Printf("Redelivered: %d\n", stats.NumRedelivered)
```

## Configuration

### Client Options

```go
type ClientOptions struct {
    URL              string        // NATS server URLs (comma-separated)
    Name             string        // Client name
    MaxReconnects    int           // Max reconnection attempts (-1 = infinite)
    ReconnectWait    time.Duration // Wait between reconnects
    Timeout          time.Duration // Connection timeout
    DrainTimeout     time.Duration // Graceful shutdown timeout
    PingInterval     time.Duration // Ping interval
    MaxPingsOut      int           // Max outstanding pings
    ReconnectHandler func(*nats.Conn)
    DisconnectHandler func(*nats.Conn, error)
    ClosedHandler    func(*nats.Conn)
}
```

**Defaults:**
- URL: `nats://localhost:4222`
- Name: `sui-rpc-shard`
- MaxReconnects: `-1` (infinite)
- ReconnectWait: `2s`
- Timeout: `10s`
- DrainTimeout: `30s`
- PingInterval: `2m`
- MaxPingsOut: `3`

### Stream Configuration

```go
type StreamConfig struct {
    Name          string
    Subjects      []string
    Retention     nats.RetentionPolicy  // WorkQueue, Interest, Limits
    Storage       nats.StorageType      // File, Memory
    Replicas      int                   // Number of replicas
    MaxAge        time.Duration         // Message max age
    MaxBytes      int64                 // Stream max size
    MaxMsgSize    int32                 // Max message size
    Discard       nats.DiscardPolicy    // Old, New
    MaxConsumers  int                   // Max consumers (-1 = unlimited)
    MaxMsgs       int64                 // Max messages (-1 = unlimited)
    MaxMsgsPerSub int64                 // Max per subject
    Duplicates    time.Duration         // Duplicate detection window
}
```

**Defaults for SUI_OBJECTS:**
- Retention: `WorkQueuePolicy`
- Storage: `FileStorage`
- Replicas: `3`
- MaxAge: `24h`
- MaxBytes: `50GB`
- MaxMsgSize: `10MB`
- Discard: `DiscardOld`

### Consumer Configuration

```go
type ConsumerConfig struct {
    Stream         string
    Name           string
    Durable        string
    FilterSubjects []string
    DeliverPolicy  nats.DeliverPolicy  // All, Last, New, ByStartSeq, ByStartTime
    AckPolicy      nats.AckPolicy      // None, All, Explicit
    AckWait        time.Duration       // Ack timeout
    MaxDeliver     int                 // Max delivery attempts
    MaxAckPending  int                 // Max unacked messages
    ReplayPolicy   nats.ReplayPolicy   // Instant, Original
    RateLimit      uint64              // Messages per second
    MaxWaiting     int                 // Max waiting pull requests (PULL consumers only)
    Heartbeat      time.Duration       // Heartbeat interval (PUSH consumers only)
}
```

**Important:** `MaxWaiting` and `Heartbeat` are **mutually exclusive**:
- **Push consumers** (auto-delivery): Set `Heartbeat > 0`, `MaxWaiting = 0`
- **Pull consumers** (manual fetch): Set `MaxWaiting > 0`, `Heartbeat = 0`

**Defaults:**
- DeliverPolicy: `DeliverAllPolicy`
- AckPolicy: `AckExplicitPolicy`
- AckWait: `30s`
- MaxDeliver: `3`
- MaxAckPending: `1000`
- ReplayPolicy: `ReplayInstantPolicy`
- MaxWaiting: `512` (use 0 for push consumers)
- Heartbeat: `5s` (use 0 for pull consumers)

## Push vs Pull Consumers

### When to Use Push Consumers

**Push consumers** automatically deliver messages to your callback function:

```go
// Push consumer - automatic delivery
sub, err := client.SubscribeToStream("SUI_OBJECTS", "node-1", func(msg *nats.Msg) {
    processMessage(msg)
    msg.Ack()
})
```

**Use push when:**
- ✅ You want real-time, low-latency message processing
- ✅ You're processing messages as they arrive
- ✅ You have consistent processing capacity
- ✅ You need simple event-driven architecture

**Configuration requirements:**
- ✅ Set `Heartbeat > 0` (e.g., 5s)
- ✅ Set `MaxWaiting = 0`
- ✅ Use `SubscribeToStream()` or `QueueSubscribeToStream()`

### When to Use Pull Consumers

**Pull consumers** let you request messages when ready:

```go
// Pull consumer - manual fetch
sub, err := client.PullSubscribe("SUI_OBJECTS", "node-1")

// Fetch messages in batches when ready
msgs, err := sub.Fetch(100, nats.MaxWait(5*time.Second))
for _, msg := range msgs {
    processMessage(msg)
    msg.Ack()
}
```

**Use pull when:**
- ✅ You need fine-grained control over message flow
- ✅ You want to batch process messages
- ✅ You have variable processing capacity
- ✅ You need better backpressure control

**Configuration requirements:**
- ✅ Set `MaxWaiting > 0` (e.g., 512)
- ✅ Set `Heartbeat = 0`
- ✅ Use `PullSubscribe()`

### Comparison

| Feature | Push | Pull |
|---------|------|------|
| **Message Delivery** | Automatic | Manual request |
| **Latency** | Lower (~ms) | Higher (~ms-s) |
| **Control** | Server-driven | Client-driven |
| **Backpressure** | Limited | Excellent |
| **Batching** | Message-by-message | Custom batch size |
| **Config: Heartbeat** | Required (>0) | Not allowed (=0) |
| **Config: MaxWaiting** | Not allowed (=0) | Required (>0) |
| **Use Case** | Real-time processing | Batch processing |

**⚠️ Important:** Setting both `Heartbeat` and `MaxWaiting` will cause an error:
```
nats: consumer idle heartbeat requires a push based consumer
```

## Advanced Usage

### Custom Reconnection Handlers

```go
opts := nats.DefaultClientOptions()
opts.ReconnectHandler = func(nc *nats.Conn) {
    log.Printf("Reconnected to %s", nc.ConnectedUrl())
}
opts.DisconnectHandler = func(nc *nats.Conn, err error) {
    log.Printf("Disconnected: %v", err)
}
opts.ClosedHandler = func(nc *nats.Conn) {
    log.Println("Connection closed")
}

client, err := nats.NewClient(opts)
```

### Queue Subscriptions

```go
// Multiple consumers in same queue group
// Only one consumer receives each message
sub, err := client.QueueSubscribe(
    "SUI_OBJECTS",
    "node-1",
    "worker-group",
    handler,
)
```

### Request/Reply Pattern

```go
// Responder
client.Subscribe("requests", func(msg *nats.Msg) {
    response := processRequest(msg.Data)
    msg.Respond(response)
})

// Requester
reply, err := client.Request("requests", []byte("data"), 5*time.Second)
if err != nil {
    log.Fatal(err)
}
fmt.Printf("Reply: %s\n", reply.Data)
```

### Batch Publishing

```go
// Publish multiple messages efficiently
subjects := []string{"sui.objects.00", "sui.objects.01", "sui.objects.02"}
data := [][]byte{obj1, obj2, obj3}

for i, subject := range subjects {
    future, _ := client.PublishAsync(subject, data[i])
    // Don't wait for each publish
}

// Flush to ensure all sent
client.Flush()
```

### Stream Management

```go
// List all streams
for stream := range client.ListStreams() {
    fmt.Printf("Stream: %s\n", stream.Config.Name)
}

// Check if stream exists
if client.StreamExists("SUI_OBJECTS") {
    fmt.Println("Stream exists")
}

// Update stream configuration
cfg := nats.DefaultStreamConfig("SUI_OBJECTS")
cfg.MaxAge = 48 * time.Hour
info, err := client.UpdateStream(cfg)

// Purge stream (delete all messages)
err = client.PurgeStream("SUI_OBJECTS")

// Delete stream
err = client.DeleteStream("SUI_OBJECTS")
```

## Error Handling

### Connection Errors

```go
client, err := nats.NewClient(opts)
if err != nil {
    if errors.Is(err, nats.ErrNoServers) {
        log.Fatal("No NATS servers available")
    }
    if errors.Is(err, nats.ErrTimeout) {
        log.Fatal("Connection timeout")
    }
    log.Fatalf("Connection failed: %v", err)
}
```

### Publish Errors

```go
err := client.Publish(subject, data)
if err != nil {
    if errors.Is(err, nats.ErrConnectionClosed) {
        log.Fatal("Connection closed")
    }
    if errors.Is(err, nats.ErrMaxPayload) {
        log.Fatal("Message too large")
    }
    log.Printf("Publish failed: %v", err)
}
```

### Consumer Errors

```go
sub, err := client.Subscribe("SUI_OBJECTS", "node-1", handler)
if err != nil {
    if errors.Is(err, nats.ErrStreamNotFound) {
        log.Fatal("Stream not found")
    }
    if errors.Is(err, nats.ErrConsumerNotFound) {
        log.Fatal("Consumer not found")
    }
    log.Fatalf("Subscribe failed: %v", err)
}
```

## Best Practices

### 1. Connection Management

```go
// Always close client when done
defer client.Close()

// Check connection status before operations
if !client.IsConnected() {
    log.Println("Not connected, waiting...")
    time.Sleep(time.Second)
}
```

### 2. Message Acknowledgment

```go
// Always acknowledge messages
msg.Ack()           // Success
msg.Nak()           // Failure, redeliver
msg.Term()          // Terminal failure, don't redeliver
msg.InProgress()    // Still processing, extend ack wait
```

### 3. Error Recovery

```go
func processMessage(msg *nats.Msg) {
    defer func() {
        if r := recover(); r != nil {
            log.Printf("Panic: %v", r)
            msg.Nak() // Negative ack on panic
        }
    }()
    
    // Process message
    if err := process(msg.Data); err != nil {
        log.Printf("Error: %v", err)
        msg.Nak()
        return
    }
    
    msg.Ack()
}
```

### 4. Graceful Shutdown

```go
func main() {
    client, _ := nats.NewClient(opts)
    
    // Handle shutdown signals
    sigCh := make(chan os.Signal, 1)
    signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
    
    go func() {
        <-sigCh
        log.Println("Shutting down...")
        client.Close() // Drains pending messages
        os.Exit(0)
    }()
    
    // Run application
    select {}
}
```

### 5. Monitoring

```go
// Periodic health checks
ticker := time.NewTicker(30 * time.Second)
go func() {
    for range ticker.C {
        status, err := client.HealthCheck(context.Background())
        if err != nil {
            log.Printf("Health check failed: %v", err)
            continue
        }
        
        log.Printf("Status: connected=%v, msgs=%d/%d",
            status.Connected, status.InMsgs, status.OutMsgs)
    }
}()
```

## Testing

### Run Tests

```bash
# All tests (requires NATS server)
go test ./nats/... -v

# Skip integration tests
go test ./nats/... -v -short

# With coverage
go test ./nats/... -cover -coverprofile=coverage.out
go tool cover -html=coverage.out
```

### Mock NATS Server

```go
import "github.com/nats-io/nats-server/v2/test"

func TestWithMockServer(t *testing.T) {
    // Start embedded NATS server
    opts := test.DefaultTestOptions
    opts.Port = 4222
    s := test.RunServer(&opts)
    defer s.Shutdown()
    
    // Create client
    client, err := nats.NewClient(&nats.ClientOptions{
        URL: "nats://localhost:4222",
    })
    if err != nil {
        t.Fatal(err)
    }
    defer client.Close()
    
    // Run tests...
}
```

## Performance Tips

### 1. Batch Operations

```go
// Batch publish for better throughput
for i := 0; i < 1000; i++ {
    client.PublishAsync(subject, data[i])
}
client.Flush() // Wait for all to complete
```

### 2. Pull Consumers

```go
// Use pull consumers for high throughput
sub, _ := client.PullSubscribe("SUI_OBJECTS", "node-1")

for {
    // Fetch in large batches
    msgs, _ := sub.Fetch(1000, nats.MaxWait(1*time.Second))
    
    // Process in parallel
    var wg sync.WaitGroup
    for _, msg := range msgs {
        wg.Add(1)
        go func(m *nats.Msg) {
            defer wg.Done()
            process(m)
            m.Ack()
        }(msg)
    }
    wg.Wait()
}
```

### 3. Connection Pooling

```go
// Create multiple clients for parallel operations
clients := make([]*nats.Client, 10)
for i := range clients {
    clients[i], _ = nats.NewClient(opts)
    defer clients[i].Close()
}

// Use round-robin for publishing
for i, data := range messages {
    client := clients[i%len(clients)]
    client.Publish(subject, data)
}
```

## Troubleshooting

### Connection Issues

```go
// Enable verbose logging
opts := nats.DefaultClientOptions()
opts.URL = "nats://localhost:4222"

client, err := nats.NewClient(opts)
if err != nil {
    log.Printf("Connection failed: %v", err)
    log.Printf("Servers tried: %v", client.Conn().Servers())
}
```

### Slow Consumers

```go
// Increase buffer sizes
opts.MaxAckPending = 10000
opts.AckWait = 60 * time.Second

// Use pull consumers instead of push
sub, _ := client.PullSubscribe("SUI_OBJECTS", "node-1")
```

### Message Loss

```go
// Enable durable consumers
cfg := nats.DefaultConsumerConfig("SUI_OBJECTS", "node-1")
cfg.Durable = "node-1-durable"
cfg.AckPolicy = nats.AckExplicitPolicy
cfg.MaxDeliver = 3

consumer, _ := client.CreateConsumer(cfg)
```

## References

- [NATS Documentation](https://docs.nats.io/)
- [JetStream Guide](https://docs.nats.io/nats-concepts/jetstream)
- [Go Client](https://github.com/nats-io/nats.go)
- [Best Practices](https://docs.nats.io/using-nats/developer)

---

**Package:** `github.com/your-org/guppy_rpc/nats`  
**Version:** 1.0.0  
**Last Updated:** 2025-10-28

