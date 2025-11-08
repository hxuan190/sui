# Mock Publisher Tool

A testing tool to publish mock BCS-encoded Sui objects to NATS without running a full Sui node.

## Purpose

- Test the complete ingestion pipeline
- Verify BCS decoding works correctly
- Load test the system
- Development and debugging

## Building

```bash
cd tools
go build -o mock_publisher mock_publisher.go
```

Or use the Makefile:

```bash
make build-tools
```

## Usage

### Basic Usage

Publish 100 objects at 10 objects/second:

```bash
./tools/mock_publisher
```

### Custom Configuration

```bash
./tools/mock_publisher \
  -nats nats://localhost:4222 \
  -count 1000 \
  -rate 50 \
  -random
```

### Continuous Publishing

For load testing, publish continuously:

```bash
./tools/mock_publisher -continuous -rate 100
```

### Sequential Prefixes

Test specific prefix ranges:

```bash
./tools/mock_publisher -random=false -count 256
```

## Flags

| Flag | Default | Description |
|------|---------|-------------|
| `-nats` | `nats://localhost:4222` | NATS server URL |
| `-count` | `100` | Number of objects to publish |
| `-rate` | `10` | Objects per second |
| `-continuous` | `false` | Publish continuously (ignores count) |
| `-random` | `true` | Use random hex prefixes |

## Examples

### 1. Quick Test (100 objects)

```bash
./tools/mock_publisher
```

### 2. Load Test (1000 objects/sec for 10 seconds)

```bash
./tools/mock_publisher -continuous -rate 1000 &
sleep 10
kill %1
```

### 3. Test All Prefixes (0x00 to 0xff)

```bash
./tools/mock_publisher -random=false -count 256 -rate 50
```

### 4. Test Specific Node's Prefixes

For Node 1 (0x00-0x3f):

```bash
# Publish 64 objects with sequential prefixes
./tools/mock_publisher -random=false -count 64 -rate 20
```

## Verification

### 1. Check NATS Stream

```bash
nats stream info SUI_OBJECTS
```

### 2. Check Node Metrics

```bash
# Check IngestService metrics
curl http://localhost:9000/health
```

### 3. Check Storage

```bash
# Query stored objects
curl -X POST http://localhost:8080/sui/getObject \
  -H "Content-Type: application/json" \
  -d '{"objectId": "0x..."}'
```

## Mock Object Format

The tool generates mock Sui Coin objects with:

- **Type:** `0x2::coin::Coin`
- **Owner:** Random address owner
- **Version:** Sequential (1, 2, 3, ...)
- **Contents:** 40 bytes (32-byte ObjectID + 8 bytes random)
- **Storage Rebate:** 1000

## Architecture

```
Mock Publisher
       ↓
NATS JetStream (sui.objects.{prefix})
       ↓
IngestService (on each node)
       ↓
BCS Decoder
       ↓
PebbleDB + TypeIndexService
```

## Performance

**Expected throughput:**
- Single publisher: ~1000 objects/sec
- Multiple publishers: Linear scaling
- Network limited, not CPU limited

## Troubleshooting

### Connection Refused

```
Failed to connect to NATS: connection refused
```

**Solution:** Start NATS server first:

```bash
# Using Docker
docker run -p 4222:4222 nats:latest -js

# Or using local NATS
nats-server -js
```

### Stream Already Exists

```
Stream already exists or failed to create
```

**This is normal** - the tool will use the existing stream.

### No Objects Received

1. Check NATS connectivity:
   ```bash
   nats stream info SUI_OBJECTS
   ```

2. Check node is running with ingestion enabled:
   ```bash
   ENABLE_INGEST=true ./bin/node
   ```

3. Check node logs for errors

## Integration with Testing

### Unit Test Helper

```go
func TestWithMockData(t *testing.T) {
    // Start mock publisher
    cmd := exec.Command("./tools/mock_publisher", "-count", "10", "-rate", "100")
    cmd.Start()
    defer cmd.Process.Kill()
    
    time.Sleep(2 * time.Second)
    
    // Your test code here
}
```

### Load Test Script

```bash
#!/bin/bash
# load_test.sh

echo "Starting load test..."

# Start 4 publishers (one per node)
for i in {1..4}; do
    ./tools/mock_publisher -continuous -rate 250 &
    PIDS[$i]=$!
done

echo "Publishing 1000 objects/sec total..."
sleep 60

# Stop publishers
for pid in ${PIDS[@]}; do
    kill $pid
done

echo "Load test complete"
```

## Future Enhancements

- [ ] Support different object types (NFTs, packages)
- [ ] Configurable owner types (shared, immutable)
- [ ] Checkpoint summary publishing
- [ ] Event publishing
- [ ] Metrics endpoint
- [ ] Replay from checkpoint file

## See Also

- [BCS_ENCODING_REFERENCE.md](../BCS_ENCODING_REFERENCE.md) - BCS format details
- [NATS_IMPLEMENTATION_SUMMARY.md](../NATS_IMPLEMENTATION_SUMMARY.md) - NATS setup
- [TASK_CHECKLIST.md](../TASK_CHECKLIST.md) - Project progress

