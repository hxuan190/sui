# Node Runtime

This runtime initializes a Sui RPC shard node that stores and serves object data.

## Overview

The node runtime starts three core services:
1. **PebbleService**: LSM-tree storage for object state
2. **TypeIndexService**: Index for querying objects by type
3. **BackendService**: TCP server handling queries from RPC servers

## Building

```bash
go build -o bin/node runtime/node.go
```

## Running

```bash
# With environment variables
NODE_ID=1 STORAGE_LOCATION=/data/node_1 TCP_ADDRESS=:9000 ./bin/node

# Or with .env file
cp runtime/.env.node.example .env
# Edit .env with your values
./bin/node
```

## Configuration

### Environment Variables

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `NODE_ID` | No | "unknown" | Unique identifier for this node |
| `STORAGE_LOCATION` | No | `./data/node_{NODE_ID}` | Base directory for storage |
| `TCP_ADDRESS` | No | `:9000` | TCP listen address for RPC requests |
| `LOG_LEVEL` | No | `info` | Logging level (trace, debug, info) |

### Storage Layout

```
{STORAGE_LOCATION}/
├── state/          # PebbleDB for object state
│   ├── 000001.sst
│   ├── MANIFEST
│   └── OPTIONS
└── index/          # PebbleDB for type index
    ├── 000001.sst
    ├── MANIFEST
    └── OPTIONS
```

## Service Lifecycle

1. **Startup**:
   - Load environment variables
   - Initialize PebbleService
   - Initialize TypeIndexService
   - Start BackendService (TCP server)

2. **Running**:
   - BackendService listens for TCP connections
   - Handles requests: sui_getObject, sui_multiGetObjects, etc.
   - Queries PebbleService for object data
   - Uses TypeIndexService for type-based queries

3. **Shutdown**:
   - Catch SIGTERM/SIGINT signal
   - Shutdown BackendService (stop accepting connections)
   - Shutdown TypeIndexService (close index DB)
   - Shutdown PebbleService (flush and close state DB)

## Health Check

Query the node's health via TCP:

```bash
echo '{"id":"test","method":"health_check","params":[]}' | nc localhost 9000
```

Response:
```json
{
  "id": "test",
  "result": {
    "status": "healthy",
    "started": true,
    "metrics": {
      "requests": 1,
      "responses": 1,
      "errors": 0
    }
  },
  "duration": 0
}
```

## Example Deployment

### Single Node

```bash
# Terminal 1: Start node
export NODE_ID=1
export STORAGE_LOCATION=/opt/node_1
export TCP_ADDRESS=:9001
./bin/node
```

### Multi-Node Setup

```bash
# Node 1 (handles prefixes 00-33)
NODE_ID=1 STORAGE_LOCATION=/opt/node_1 TCP_ADDRESS=:9001 ./bin/node &

# Node 2 (handles prefixes 34-66)
NODE_ID=2 STORAGE_LOCATION=/opt/node_2 TCP_ADDRESS=:9002 ./bin/node &

# Node 3 (handles prefixes 67-99)
NODE_ID=3 STORAGE_LOCATION=/opt/node_3 TCP_ADDRESS=:9003 ./bin/node &

# Node 4 (handles prefixes 9a-cc)
NODE_ID=4 STORAGE_LOCATION=/opt/node_4 TCP_ADDRESS=:9004 ./bin/node &

# Node 5 (handles prefixes cd-ff)
NODE_ID=5 STORAGE_LOCATION=/opt/node_5 TCP_ADDRESS=:9005 ./bin/node &
```

## Supported RPC Methods

The BackendService handles these methods via TCP:

- `sui_getObject` - Get single object by ID
- `sui_multiGetObjects` - Get multiple objects by IDs
- `sui_getObjectsByType` - Query all objects of a specific type
- `sui_getOwnedObjects` - Query objects owned by an address
- `health_check` - Node health status

## Architecture

```
┌─────────────────────────────────────────────┐
│           RPC Server (Dealer)                │
│         Sends queries via TCP                │
└─────────────────┬───────────────────────────┘
                  │ TCP
                  ▼
┌─────────────────────────────────────────────┐
│         BackendService (this runtime)        │
│           Listens on TCP_ADDRESS             │
├─────────────────────────────────────────────┤
│                                              │
│  ┌────────────────┐   ┌─────────────────┐  │
│  │ PebbleService  │   │ TypeIndexService │  │
│  │ (Object State) │   │ (Type→ObjectID) │  │
│  └────────────────┘   └─────────────────┘  │
│                                              │
└─────────────────────────────────────────────┘
```

## Notes

- **NATS Integration**: Currently skipped as no VPS/server available yet
  - IngestService (NATS consumer) will be added later
  - For now, objects must be inserted manually or via tests
  
- **No Authentication**: TCP connections are not authenticated
  - Deploy behind firewall or VPN
  - Only allow connections from trusted RPC servers

- **Storage Growth**: Monitor disk space
  - PebbleDB uses LSM-tree (write-ahead log + SST files)
  - Compaction runs automatically
  - Plan for ~10-50GB per node depending on object count

## Troubleshooting

### "Failed to start PebbleService"
- Check STORAGE_LOCATION directory exists and is writable
- Ensure no other process is using the same path
- Check disk space

### "Failed to start BackendService"
- Check TCP_ADDRESS is not already in use
- Verify port is not blocked by firewall
- Try different port

### "Connection refused" from RPC server
- Verify node is running: `ps aux | grep node`
- Check node logs for errors
- Test with netcat: `nc localhost 9000`
- Verify firewall allows connections

## Performance Tips

1. **Storage**: Use SSD/NVMe for better performance
2. **Memory**: Allocate 2-4GB RAM per node
3. **CPU**: 2-4 cores recommended
4. **Network**: Low-latency network between RPC and nodes

## Future Enhancements

- Add NATS IngestService integration
- Add StoreService for write buffering
- Add IndexerService for async indexing
- Add metrics endpoint (Prometheus)
- Add configuration reload without restart
